package main

import (
	// os reads and writes files in the tests.
	"os"
	// path/filepath builds file paths for Windows and Linux.
	"path/filepath"
	// strings.Contains checks the report text.
	"strings"
	"testing"
)

// TestScanFolder scans testlogs/ and checks the PASS/FAIL result per file.
func TestScanFolder(t *testing.T) {
	results, err := scanFolder("testlogs")
	if err != nil {
		t.Fatal(err)
	}

	// Expected PASS (true) or FAIL (false) for each test log.
	want := map[string]bool{
		"01_clean.log":        true,
		"02_error.log":        false,
		"03_warning.log":      false,
		"04_uninit_merge.log": false,
		"05_char_to_num.log":  false, // "Invalid numeric data" is MEDIUM
		"06_long_run.log":     true,
	}
	if len(results) != len(want) {
		t.Fatalf("got %d results, want %d", len(results), len(want))
	}
	for _, r := range results {
		if r.Passed != want[r.Path] {
			t.Errorf("%s: Passed=%v, want %v", r.Path, r.Passed, want[r.Path])
		}
	}
}

// TestSummarizeCounts checks the ERROR / WARNING / NOTE counts for one log.
func TestSummarizeCounts(t *testing.T) {
	lines, err := readLines("testlogs/02_error.log")
	if err != nil {
		t.Fatal(err)
	}
	r := summarize("02_error.log", findIssues(lines))
	if r.Errors != 4 || r.Warnings != 1 || r.Notes != 0 {
		t.Errorf("got E=%d W=%d N=%d, want 4/1/0", r.Errors, r.Warnings, r.Notes)
	}
}

// TestSubfoldersAndExtension checks subfolders are scanned and only .log files count.
func TestSubfoldersAndExtension(t *testing.T) {
	// t.TempDir makes an empty folder that is deleted after the test.
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub", "deeper")
	// os.MkdirAll creates a folder and any missing parent folders.
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}

	// Create three files: two logs (one upper-case .LOG) and one non-log.
	writeFile(t, filepath.Join(dir, "a.log"), "NOTE: all fine\n")
	writeFile(t, filepath.Join(sub, "b.LOG"), "ERROR: broken\r\n")
	writeFile(t, filepath.Join(dir, "notes.txt"), "ERROR: not a log\n")

	results, err := scanFolder(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 {
		t.Fatalf("got %d results, want 2", len(results))
	}
	if !results[0].Passed || results[1].Passed {
		t.Errorf("want a.log PASS and b.LOG FAIL, got %v and %v", results[0].Passed, results[1].Passed)
	}
}

// TestReportIsSafeAndOffline checks the HTML escapes log text and has no web links.
func TestReportIsSafeAndOffline(t *testing.T) {
	// A log line with HTML inside must be escaped, not run as code.
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "x.log"), "ERROR: bad <script>alert(1)</script>\n")
	results, err := scanFolder(dir)
	if err != nil {
		t.Fatal(err)
	}

	// Write the report into the temp folder and read it back.
	reportPath := filepath.Join(dir, "report.html")
	if err := writeReport(reportPath, dir, results); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatal(err)
	}
	html := string(data)

	// Check: summary present, log text escaped, no internet links.
	if !strings.Contains(html, "0 of 1 logs passed") {
		t.Error("summary line missing")
	}
	if strings.Contains(html, "<script>alert(1)") {
		t.Error("log text was not escaped")
	}
	for _, bad := range []string{"http://", "https://", "src="} {
		if strings.Contains(html, bad) {
			t.Errorf("report contains %q; it must work offline", bad)
		}
	}
}

// writeFile is a small test helper that creates a file with some text.
func writeFile(t *testing.T, path, text string) {
	// os.WriteFile creates the file and writes all the text at once.
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}
