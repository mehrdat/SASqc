package main

import (
	// os reads the report file back.
	"os"
	// path/filepath builds file paths for Windows and Linux.
	"path/filepath"
	// strings.Contains checks the report text.
	"strings"
	"testing"
)

// TestCompareLogs compares the old/new test logs in testdata/.
func TestCompareLogs(t *testing.T) {
	oldLines, err := readLines("testdata/diff_old.log")
	if err != nil {
		t.Fatal(err)
	}
	newLines, err := readLines("testdata/diff_new.log")
	if err != nil {
		t.Fatal(err)
	}
	diff := compareLogs(oldLines, newLines)

	// One new ERROR, one removed WARNING.
	if len(diff.NewMessages) != 1 || diff.NewMessages[0].Text != "ERROR: Variable AGEGRP not found." {
		t.Errorf("new messages = %+v", diff.NewMessages)
	}
	// The new ERROR comes after program line 16 ("16  run;" of PROC FREQ).
	if len(diff.NewMessages) == 1 && diff.NewMessages[0].ProgramLine != 16 {
		t.Errorf("new ERROR program line = %d, want 16", diff.NewMessages[0].ProgramLine)
	}
	if len(diff.RemovedMessages) != 1 || diff.RemovedMessages[0].Kind != "WARNING" {
		t.Errorf("removed messages = %+v", diff.RemovedMessages)
	}

	// WORK.ADSL lost 2 rows; WORK.EMPTY is new and empty. Both are worse.
	want := map[string]string{"WORK.ADSL": "fewer", "WORK.EMPTY": "added"}
	if len(diff.Datasets) != 2 {
		t.Fatalf("got %d data sets, want 2: %+v", len(diff.Datasets), diff.Datasets)
	}
	for _, d := range diff.Datasets {
		if d.Status != want[d.Name] || !d.Worse {
			t.Errorf("%s: status %q worse %v, want %q worse true", d.Name, d.Status, d.Worse, want[d.Name])
		}
	}

	// 0.98 s -> 2.40 s is slower.
	if !diff.TimeWorse {
		t.Errorf("run time %v -> %v should be worse", diff.OldTotal, diff.NewTotal)
	}

	// 1 new ERROR + 2 data sets + run time = 4.
	if diff.WorseCount != 4 {
		t.Errorf("WorseCount = %d, want 4", diff.WorseCount)
	}
}

// TestCompareSameLog checks that a log compared with itself has no changes.
func TestCompareSameLog(t *testing.T) {
	lines, err := readLines("testlogs/02_error.log")
	if err != nil {
		t.Fatal(err)
	}
	diff := compareLogs(lines, lines)
	if diff.WorseCount != 0 || len(diff.RemovedMessages) != 0 {
		t.Errorf("same log: WorseCount=%d removed=%d, want 0 and 0", diff.WorseCount, len(diff.RemovedMessages))
	}
}

// TestMessagesOnlyInCountsRepeats checks repeated messages are counted one by one.
func TestMessagesOnlyInCountsRepeats(t *testing.T) {
	a := Message{Text: "WARNING: A"}
	b := Message{Text: "WARNING: B"}
	oldList := []Message{a}
	newList := []Message{a, a, b}

	// The new log has one extra "A" and one "B".
	if got := messagesOnlyIn(newList, oldList); len(got) != 2 {
		t.Errorf("got %d new messages, want 2", len(got))
	}
	if got := messagesOnlyIn(oldList, newList); len(got) != 0 {
		t.Errorf("got %d removed messages, want 0", len(got))
	}
}

// TestParseDatasetLine checks the data set NOTE is read correctly.
func TestParseDatasetLine(t *testing.T) {
	name, obs, ok := parseDatasetLine("NOTE: The data set WORK.ADSL has 120 observations and 12 variables.")
	if !ok || name != "WORK.ADSL" || obs != 120 {
		t.Errorf("got %q %d %v", name, obs, ok)
	}
	// Other NOTEs must be ignored.
	if _, _, ok := parseDatasetLine("NOTE: There were 120 observations read from the data set WORK.ADSL."); ok {
		t.Error("'There were ... read' line should not count")
	}
}

// TestDatasetMissingInNew checks a data set that the new run did not create.
func TestDatasetMissingInNew(t *testing.T) {
	changes := compareDatasets([]datasetCount{{"WORK.A", 10}}, nil)
	if len(changes) != 1 || changes[0].Status != "missing" || !changes[0].Worse {
		t.Errorf("got %+v", changes)
	}
}

// TestIsSlower checks the "clearly slower" rule (>10% AND >=1 second).
func TestIsSlower(t *testing.T) {
	cases := []struct {
		oldSec, newSec float64
		want           bool
	}{
		{0.98, 2.40, true},  // +1.42 s, +145%
		{100, 105, false},   // +5 s but only +5%
		{100, 120, true},    // +20 s, +20%
		{0.10, 0.50, false}, // +400% but only +0.4 s
		{10, 5, false},      // faster
		{0, 2, true},        // no old time
	}
	for _, c := range cases {
		if got := isSlower(c.oldSec, c.newSec); got != c.want {
			t.Errorf("isSlower(%v, %v) = %v, want %v", c.oldSec, c.newSec, got, c.want)
		}
	}
}

// TestDiffReport checks the HTML diff report content and that it works offline.
func TestDiffReport(t *testing.T) {
	oldLines, _ := readLines("testdata/diff_old.log")
	newLines, _ := readLines("testdata/diff_new.log")
	diff := compareLogs(oldLines, newLines)

	reportPath := filepath.Join(t.TempDir(), "diff.html")
	if err := writeDiffReport(reportPath, diff); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatal(err)
	}
	html := string(data)

	for _, want := range []string{"4 thing(s) got worse", "ERROR: Variable AGEGRP not found.", "WORK.EMPTY", "-2", "1.42 s", "144.9%"} {
		if !strings.Contains(html, want) {
			t.Errorf("report is missing %q", want)
		}
	}
	for _, bad := range []string{"http://", "https://", "src="} {
		if strings.Contains(html, bad) {
			t.Errorf("report contains %q; it must work offline", bad)
		}
	}
}
