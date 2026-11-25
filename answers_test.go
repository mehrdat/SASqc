package main

import (
	// os reads and writes files in the tests.
	"os"
	// path/filepath builds file paths for Windows and Linux.
	"path/filepath"
	// strings helpers build and check text.
	"strings"
	"testing"
)

// TestProgramLineNumbers checks program lines are found and page headers ignored.
func TestProgramLineNumbers(t *testing.T) {
	lines := []string{
		"1                                   The SAS System", // page header: line 1
		"NOTE: Copyright (c) 2016 by SAS Institute Inc.",     // still 1
		"12         data work.a;",                            // program line 12
		"13         run;",                                    // program line 13
		"NOTE: The data set WORK.A has 5 observations.",      // belongs to 13
		"2                                   The SAS System", // page header: smaller, ignored
		"18452 records created in /out/x.csv from WORK.A.",   // one space: not a program line
		"14",                // empty program line 14
		"ERROR: Something.", // belongs to 14
	}
	want := []int{1, 1, 12, 13, 13, 13, 13, 14, 14}
	got := programLineNumbers(lines)
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d (%q): got %d, want %d", i+1, lines[i], got[i], want[i])
		}
	}
}

// TestLineLabel checks the text for log line and program line.
func TestLineLabel(t *testing.T) {
	if got := lineLabel(31, 7); got != "line 31 (program line 7)" {
		t.Errorf("got %q", got)
	}
	if got := lineLabel(5, 0); got != "line 5" {
		t.Errorf("got %q", got)
	}
}

// TestFindingsHaveProgramLine checks findings get the program line of their statement.
func TestFindingsHaveProgramLine(t *testing.T) {
	lines, err := readLines("testlogs/02_error.log")
	if err != nil {
		t.Fatal(err)
	}
	// "ERROR: Variable AEDUR not found." comes after program line 11 ("11  run;").
	for _, f := range findIssues(lines) {
		if strings.Contains(f.Text, "AEDUR") && f.ProgramLine != 11 {
			t.Errorf("AEDUR error: program line %d, want 11", f.ProgramLine)
		}
	}
}

// TestUnreadableFileIsFailRow checks a log that cannot be read becomes a FAIL row.
func TestUnreadableFileIsFailRow(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "good.log"), "NOTE: fine\n")
	// A single line longer than the 1 MB limit makes reading fail
	// (this works the same on Windows and Linux, unlike file permissions).
	writeFile(t, filepath.Join(dir, "huge.log"), strings.Repeat("x", 2*1024*1024))

	results, err := scanFolder(dir)
	if err != nil {
		t.Fatalf("scan should not stop: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("got %d results, want 2", len(results))
	}
	huge := results[1]
	if huge.Path != "huge.log" || huge.Passed || huge.ReadError == "" {
		t.Errorf("huge.log: %+v, want FAIL with ReadError", huge)
	}

	// The report shows the read error.
	reportPath := filepath.Join(dir, reportFileName)
	if err := writeReport(reportPath, dir, results); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(reportPath)
	if !strings.Contains(string(data), "Cannot read file:") {
		t.Error("report does not show the read error")
	}
}

// TestRunFolderWritesInsideFolder checks the report goes into the scanned folder
// and ok is false when a log fails.
func TestRunFolderWritesInsideFolder(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.log"), "ERROR: broken\n")

	ok, err := runFolder(dir)
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Error("ok should be false: a.log has an ERROR")
	}
	// os.Stat fails if the file does not exist.
	if _, err := os.Stat(filepath.Join(dir, reportFileName)); err != nil {
		t.Errorf("report not written inside the folder: %v", err)
	}
}

// TestMessageKeyIgnoresNumbers checks numbers are ignored but error codes are not.
func TestMessageKeyIgnoresNumbers(t *testing.T) {
	a := "WARNING: The data set WORK.AE may be incomplete. There were 0 observations."
	b := "WARNING: The data set WORK.AE may be incomplete. There were 3 observations."
	if messageKey(a) != messageKey(b) {
		t.Error("messages that differ only in a number should match")
	}
	if messageKey("ERROR 22-322: Syntax error.") == messageKey("ERROR 180-322: Syntax error.") {
		t.Error("different error codes must not match")
	}
	if messageKey("ERROR: Variable AVAL1 not found.") == messageKey("ERROR: Variable AVAL2 not found.") {
		t.Error("digits inside a variable name must not be ignored")
	}
}

// TestDatasetMoreIsNotWorse checks "more rows" is marked but not counted as worse.
func TestDatasetMoreIsNotWorse(t *testing.T) {
	changes := compareDatasets([]datasetCount{{"WORK.A", 10}}, []datasetCount{{"WORK.A", 12}})
	if changes[0].Status != "more" || changes[0].Worse {
		t.Errorf("got %+v, want status more, not worse", changes[0])
	}
}

// TestCompareSteps checks steps are matched by name and position.
func TestCompareSteps(t *testing.T) {
	oldSteps := []Step{{Name: "DATA", RealSec: 1}, {Name: "PROC SORT", RealSec: 10}, {Name: "DATA", RealSec: 2}}
	newSteps := []Step{{Name: "DATA", RealSec: 1}, {Name: "PROC SQL", RealSec: 3}, {Name: "PROC SORT", RealSec: 30}, {Name: "DATA", RealSec: 2}}

	changes := compareSteps(oldSteps, newSteps)
	if len(changes) != 4 {
		t.Fatalf("got %d step changes, want 4", len(changes))
	}
	// PROC SQL is new; PROC SORT went from 10 s to 30 s (worse); the DATA steps are the same.
	if changes[1].Name != "PROC SQL" || changes[1].InOld {
		t.Errorf("PROC SQL should be added: %+v", changes[1])
	}
	if changes[2].Name != "PROC SORT" || !changes[2].Worse {
		t.Errorf("PROC SORT should be worse: %+v", changes[2])
	}
	if changes[0].Worse || changes[3].Worse {
		t.Error("DATA steps did not change and should not be worse")
	}
}

// TestDiffStepRowsInReport checks the step table appears in the diff report.
func TestDiffStepRowsInReport(t *testing.T) {
	oldLines, _ := readLines("testdata/diff_old.log")
	newLines, _ := readLines("testdata/diff_new.log")
	diff := compareLogs(oldLines, newLines)

	// The new log has one extra DATA step (WORK.EMPTY); 4 steps in total.
	if len(diff.Steps) != 4 {
		t.Errorf("got %d step changes, want 4", len(diff.Steps))
	}

	reportPath := filepath.Join(t.TempDir(), "diff.html")
	if err := writeDiffReport(reportPath, diff); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(reportPath)
	if !strings.Contains(string(data), "Run time per step") || !strings.Contains(string(data), "added") {
		t.Error("diff report is missing the step table")
	}
}
