package main

import (
	// bytes.Equal compares file contents.
	"bytes"
	// os creates temporary test files.
	"os"
	// path/filepath builds file paths for Windows and Linux.
	"path/filepath"
	// strings.Contains checks messages and page text.
	"strings"
	"testing"
	// time gives fixed time stamps for fake snapshots.
	"time"
)

// testStamp is the fake log time used in these tests.
var testStamp = time.Date(2026, 11, 25, 10, 42, 5, 123456789, time.UTC)

// fakeScan returns one scanned log and its snapshot.
func fakeScan(path string, errors int, stamp time.Time) ([]LogResult, map[string]fileState) {
	result := LogResult{Path: path, Errors: errors, Passed: errors == 0, TotalSec: 41, TotalFromSAS: true}
	snap := map[string]fileState{path: {Size: 100, ModTime: stamp}}
	return []LogResult{result}, snap
}

// TestMergeAddsRun checks a new log becomes a program row and a run.
func TestMergeAddsRun(t *testing.T) {
	var m Master
	results, snap := fakeScan(filepath.Join("sub", "t_demog.log"), 2, testStamp)
	mergeScan(&m, results, snap)

	if len(m.Programs) != 1 || len(m.Runs) != 1 {
		t.Fatalf("got %d programs, %d runs; want 1, 1", len(m.Programs), len(m.Runs))
	}
	p := m.Programs[0]
	if p.Name != "sub/t_demog" || p.Log != "FAIL" || p.Errors != 2 || p.Runs != 1 || p.QCStatus != "Not started" {
		t.Errorf("program row: %+v", p)
	}
	if p.LastRun != "2026-11-25 10:42:05" || m.Runs[0].When != "2026-11-25 10:42:05" {
		t.Errorf("time: last run %q, run %q", p.LastRun, m.Runs[0].When)
	}
}

// TestMergeNoDuplicateRun checks that an unchanged log is counted once,
// also after saving and reading the file back.
func TestMergeNoDuplicateRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "S_master.xlsx")
	results, snap := fakeScan("t_demog.log", 0, testStamp)

	// First update: write the file.
	var m Master
	mergeScan(&m, results, snap)
	if err := saveMaster(path, m); err != nil {
		t.Fatal(err)
	}

	// Second update with the same log: read back, merge again.
	loaded, err := loadMaster(path)
	if err != nil {
		t.Fatal(err)
	}
	mergeScan(&loaded, results, snap)
	if len(loaded.Runs) != 1 || loaded.Programs[0].Runs != 1 {
		t.Errorf("got %d runs (count %d), want 1", len(loaded.Runs), loaded.Programs[0].Runs)
	}

	// A newer log time is a second run.
	results, snap = fakeScan("t_demog.log", 0, testStamp.Add(time.Hour))
	mergeScan(&loaded, results, snap)
	if len(loaded.Runs) != 2 || loaded.Programs[0].Runs != 2 {
		t.Errorf("after rerun: got %d runs, want 2", len(loaded.Runs))
	}
}

// TestMergeUnfinishedRun checks that one long run, seen while SAS is still
// writing, gives one history row; a smaller log later is a new run.
func TestMergeUnfinishedRun(t *testing.T) {
	var m Master
	scan := func(size int64, finished bool, errors int, stamp time.Time) {
		r := LogResult{Path: "t_lb.log", Errors: errors, Passed: errors == 0, TotalFromSAS: finished}
		mergeScan(&m, []LogResult{r}, map[string]fileState{"t_lb.log": {Size: size, ModTime: stamp}})
	}

	// Half-written, then finished with more errors: one row, final counts.
	scan(100, false, 0, testStamp)
	scan(300, true, 2, testStamp.Add(time.Minute))
	if len(m.Runs) != 1 || m.Runs[0].Log != "FAIL" || m.Runs[0].Errors != 2 || m.Runs[0].Size != 300 {
		t.Fatalf("after finish: %+v", m.Runs)
	}

	// Next run starts (SAS overwrote the log, it is smaller): new row.
	scan(80, false, 0, testStamp.Add(time.Hour))
	if len(m.Runs) != 2 || m.Runs[1].Log != "not finished" || m.Programs[0].Runs != 2 {
		t.Errorf("after new session: %+v", m.Runs)
	}
}

// TestMergeMissingLog checks that a deleted log keeps its row and notes.
func TestMergeMissingLog(t *testing.T) {
	m := Master{Programs: []Program{{Name: "t_ae", Log: "PASS", QCStatus: "Final", QCNote: "ok"}}}
	mergeScan(&m, nil, map[string]fileState{})

	p := m.Programs[0]
	if p.Log != "log missing" || p.QCStatus != "Final" || p.QCNote != "ok" {
		t.Errorf("got %+v", p)
	}
}

// TestMasterKeepsPeopleColumns checks that what people typed, and extra
// columns they added, survive a save, a reload, and a new merge.
func TestMasterKeepsPeopleColumns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "S_master.xlsx")
	m := Master{
		Programs: []Program{{
			Name: "t_demog", QCStatus: "Differences", QCNote: "PSA differs pt 1, 2",
			Who: "A.B.", Date: "2026-11-25", Extra: map[string]string{"Reviewer 2": "C.D."},
		}},
		ExtraHeaders: []string{"Reviewer 2"},
	}
	if err := saveMaster(path, m); err != nil {
		t.Fatal(err)
	}

	loaded, err := loadMaster(path)
	if err != nil {
		t.Fatal(err)
	}
	results, snap := fakeScan("t_demog.log", 1, testStamp)
	mergeScan(&loaded, results, snap)

	p := loaded.Programs[0]
	if p.QCStatus != "Differences" || p.QCNote != "PSA differs pt 1, 2" || p.Who != "A.B." || p.Date != "2026-11-25" {
		t.Errorf("people columns lost: %+v", p)
	}
	if p.Extra["Reviewer 2"] != "C.D." || len(loaded.ExtraHeaders) != 1 {
		t.Errorf("extra column lost: %+v %v", p.Extra, loaded.ExtraHeaders)
	}
	if p.Errors != 1 {
		t.Errorf("sasqc columns not updated: %+v", p)
	}
}

// TestSaveRefusesUnreadable checks that a master file that cannot be read
// is never overwritten, so no typed notes are lost.
func TestSaveRefusesUnreadable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "S_master.xlsx")
	garbage := []byte("not an xlsx file")
	os.WriteFile(path, garbage, 0o644)

	if _, err := loadMaster(path); err == nil {
		t.Error("loadMaster: want an error")
	}
	if err := saveMaster(path, Master{}); err == nil {
		t.Error("saveMaster: want an error")
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(after, garbage) {
		t.Error("the unreadable file was changed")
	}
}

// TestSaveSeesLockFile checks that a file open in Excel is not written.
func TestSaveSeesLockFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "S_master.xlsx")
	os.WriteFile(filepath.Join(dir, "~$S_master.xlsx"), []byte("x"), 0o644)

	err := saveMaster(path, Master{})
	if err == nil || !strings.Contains(err.Error(), "~$S_master.xlsx") {
		t.Errorf("want an error naming the lock file, got %v", err)
	}
	if _, statErr := os.Stat(path); statErr == nil {
		t.Error("file was written although it is open")
	}
}

// TestDateSerial checks that an Excel date number becomes a date.
func TestDateSerial(t *testing.T) {
	if got := dateText("46351"); got != "2026-11-25" {
		t.Errorf("46351: got %q", got)
	}
	if got := dateText("25 Nov"); got != "25 Nov" {
		t.Errorf("text date: got %q", got)
	}
}

// TestMasterHTML checks the board page shows the counts and the rows.
func TestMasterHTML(t *testing.T) {
	path := filepath.Join(t.TempDir(), "S_master.html")
	m := Master{
		Study: "S",
		Programs: []Program{
			{Name: "t_ae", Log: "PASS", QCStatus: "Final"},
			{Name: "t_demog", Log: "FAIL", QCStatus: "Differences", QCNote: "PSA <differs>"},
		},
		Runs: []Run{{When: "2026-11-25 10:42:05", Program: "t_demog", Log: "FAIL"}},
	}
	if err := writeMasterHTML(path, m, 0); err != nil {
		t.Fatal(err)
	}
	page, _ := os.ReadFile(path)
	text := string(page)
	for _, want := range []string{"1 of 2 final", "1 differences", "1 log problems", "t_demog", "PSA &lt;differs&gt;", "2026-11-25 10:42:05"} {
		if !strings.Contains(text, want) {
			t.Errorf("page is missing %q", want)
		}
	}
	if strings.Contains(text, "http://") || strings.Contains(text, "https://") {
		t.Error("page must not link to the internet")
	}
}

// TestParseArgs checks the --study option in both spellings.
func TestParseArgs(t *testing.T) {
	words, study, err := parseArgs([]string{"watch", "logs", "--study", "ABC123"})
	if err != nil || study != "ABC123" || len(words) != 2 || words[1] != "logs" {
		t.Errorf("got %v %q %v", words, study, err)
	}
	_, study, _ = parseArgs([]string{"master", "--study=XY", "logs"})
	if study != "XY" {
		t.Errorf("got %q", study)
	}
	if _, _, err := parseArgs([]string{"master", "logs", "--study"}); err == nil {
		t.Error("want an error for --study without a name")
	}
}
