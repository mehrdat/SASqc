package main

import (
	// os creates temporary test files.
	"os"
	// path/filepath builds file paths for Windows and Linux.
	"path/filepath"
	// reflect.DeepEqual compares two lists item by item.
	"reflect"
	// strings.Contains checks the report text.
	"strings"
	"testing"
	// time gives fixed time stamps for fake snapshots.
	"time"
)

// TestSnapshotOnlyLogs checks that only .log files (any case, also in
// subfolders) are in the snapshot, so writing the report never counts as a change.
func TestSnapshotOnlyLogs(t *testing.T) {
	// Make a folder with two logs, one report, and a subfolder.
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "sub"), 0o755)
	os.WriteFile(filepath.Join(dir, "a.log"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(dir, "qc_report.html"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(dir, "sub", "b.LOG"), []byte("x"), 0o644)

	snap, err := snapshotLogs(dir)
	if err != nil {
		t.Fatal(err)
	}

	// Only the two logs, with paths relative to the folder.
	if len(snap) != 2 {
		t.Fatalf("got %d files, want 2: %v", len(snap), snap)
	}
	for _, name := range []string{"a.log", filepath.Join("sub", "b.LOG")} {
		if _, found := snap[name]; !found {
			t.Errorf("missing %s in snapshot", name)
		}
	}
}

// fakeSnap builds a snapshot from file name -> size, all with the same time.
func fakeSnap(sizes map[string]int64) map[string]fileState {
	snap := map[string]fileState{}
	stamp := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for name, size := range sizes {
		snap[name] = fileState{Size: size, ModTime: stamp}
	}
	return snap
}

// TestWatcherNoChange checks that nothing happens when no log changed.
func TestWatcherNoChange(t *testing.T) {
	s := fakeSnap(map[string]int64{"a.log": 10})
	w := watcher{reported: s, previous: s}
	if w.check(s) {
		t.Error("rebuild without any change")
	}
}

// TestWatcherWaitsUntilStable checks that a growing log is only reported
// once its size stays the same for two checks in a row.
func TestWatcherWaitsUntilStable(t *testing.T) {
	s1 := fakeSnap(map[string]int64{"a.log": 10})
	s2 := fakeSnap(map[string]int64{"a.log": 20})
	s3 := fakeSnap(map[string]int64{"a.log": 30})
	w := watcher{reported: s1, previous: s1}

	// Each step: the new snapshot, and whether a rebuild is expected.
	steps := []struct {
		snap map[string]fileState
		want bool
	}{
		{s2, false}, // started growing
		{s3, false}, // still growing
		{s3, true},  // stable now: rebuild
		{s3, false}, // already reported
	}
	for i, step := range steps {
		if got := w.check(step.snap); got != step.want {
			t.Errorf("step %d: got %v, want %v", i+1, got, step.want)
		}
	}
}

// TestWatcherRebuildsOnDelete checks that removing a log also updates the report.
func TestWatcherRebuildsOnDelete(t *testing.T) {
	both := fakeSnap(map[string]int64{"a.log": 10, "b.log": 10})
	onlyA := fakeSnap(map[string]int64{"a.log": 10})
	w := watcher{reported: both, previous: both}

	if w.check(onlyA) {
		t.Error("first check after delete: rebuild too early")
	}
	if !w.check(onlyA) {
		t.Error("second check after delete: no rebuild")
	}
}

// TestChangedNames checks the list of added, changed, and removed logs.
func TestChangedNames(t *testing.T) {
	old := fakeSnap(map[string]int64{"a.log": 1, "b.log": 1, "c.log": 1})
	new := fakeSnap(map[string]int64{"a.log": 1, "b.log": 2, "d.log": 1})

	got := changedNames(old, new)
	want := []string{"b.log", "c.log", "d.log"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// TestReportRefresh checks that only the watch-mode report reloads itself.
func TestReportRefresh(t *testing.T) {
	results, err := scanFolder("testlogs")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()

	// Watch mode: the page has the refresh tag.
	watchPath := filepath.Join(dir, "watch.html")
	if err := writeReportRefresh(watchPath, "testlogs", results, 10); err != nil {
		t.Fatal(err)
	}
	page, _ := os.ReadFile(watchPath)
	if !strings.Contains(string(page), `http-equiv="refresh" content="10"`) {
		t.Error("watch report has no refresh tag")
	}

	// Normal folder report: no refresh tag.
	plainPath := filepath.Join(dir, "plain.html")
	if err := writeReport(plainPath, "testlogs", results); err != nil {
		t.Fatal(err)
	}
	page, _ = os.ReadFile(plainPath)
	if strings.Contains(string(page), `http-equiv="refresh"`) {
		t.Error("normal report should not refresh")
	}
}
