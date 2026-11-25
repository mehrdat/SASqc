package main

import (
	// math.Abs gives the distance between two numbers (for comparing decimals).
	"math"
	// os reads the report file back.
	"os"
	// path/filepath builds file paths for Windows and Linux.
	"path/filepath"
	// strings.Contains checks the report text.
	"strings"
	"testing"
)

// near reports whether two decimal numbers are almost equal.
func near(a, b float64) bool {
	return math.Abs(a-b) < 0.001
}

// TestParseDuration checks all three SAS time formats and bad input.
func TestParseDuration(t *testing.T) {
	cases := []struct {
		text string
		want float64
		ok   bool
	}{
		{"0.02 seconds", 0.02, true},
		{"   1.23 seconds  ", 1.23, true},
		{"1.00 second", 1.00, true},
		{"1:02.45", 62.45, true},
		{"2:14.38", 134.38, true},
		{"1:02:03.45", 3723.45, true},
		{"abc", 0, false},
		{"1:2:3:4", 0, false},
	}
	for _, c := range cases {
		got, ok := parseDuration(c.text)
		if ok != c.ok || !near(got, c.want) {
			t.Errorf("parseDuration(%q) = %v, %v; want %v, %v", c.text, got, ok, c.want, c.ok)
		}
	}
}

// TestFormatDuration checks seconds are shown in a readable way.
func TestFormatDuration(t *testing.T) {
	cases := map[float64]string{
		0.39:    "0.39 s",
		62.45:   "1:02.45",
		375.04:  "6:15.04",
		3723.45: "1:02:03.45",
	}
	for sec, want := range cases {
		if got := formatDuration(sec); got != want {
			t.Errorf("formatDuration(%v) = %q, want %q", sec, got, want)
		}
	}
}

// TestParseStepsLongRun checks the long test log: 13 steps and the total time.
func TestParseStepsLongRun(t *testing.T) {
	lines, err := readLines("testlogs/06_long_run.log")
	if err != nil {
		t.Fatal(err)
	}
	steps, total, found := parseSteps(lines)

	if len(steps) != 13 {
		t.Errorf("got %d steps, want 13", len(steps))
	}
	if !found || !near(total, 375.04) {
		t.Errorf("total = %v (found %v), want 375.04", total, found)
	}

	// The slowest step is PROC IMPORT (2:14.38), then PROC LOGISTIC (1:03.52).
	top := slowestSteps(steps, 10)
	if len(top) != 10 {
		t.Fatalf("got %d top steps, want 10", len(top))
	}
	if top[0].Name != "PROC IMPORT" || !near(top[0].RealSec, 134.38) || !near(top[0].CPUSec, 111.02) {
		t.Errorf("slowest = %+v, want PROC IMPORT 134.38 / 111.02", top[0])
	}
	if top[1].Name != "PROC LOGISTIC" {
		t.Errorf("second slowest = %s, want PROC LOGISTIC", top[1].Name)
	}
}

// TestParseStepsFullstimerAndNoTotal checks FULLSTIMER lines and a log with no end NOTE.
func TestParseStepsFullstimerAndNoTotal(t *testing.T) {
	lines := []string{
		"NOTE: PROCEDURE SQL used (Total process time):",
		"      real time           1:02:03.45",
		"      user cpu time       10.00 seconds",
		"      system cpu time     2.00 seconds",
		"      memory              5120.00k",
		"      cpu time            12.00 seconds",
		"",
		"NOTE: DATA statement used:",
		"      real time           0.50 seconds",
		"      cpu time            0.40 seconds",
	}
	steps, _, found := parseSteps(lines)

	if found {
		t.Error("found should be false: there is no 'The SAS System used' line")
	}
	if len(steps) != 2 {
		t.Fatalf("got %d steps, want 2", len(steps))
	}
	// "user cpu time" must not be read as "cpu time".
	if !near(steps[0].RealSec, 3723.45) || !near(steps[0].CPUSec, 12.00) {
		t.Errorf("SQL step = %+v, want real 3723.45, cpu 12.00", steps[0])
	}
	if steps[1].Name != "DATA" || !near(steps[1].RealSec, 0.50) {
		t.Errorf("DATA step = %+v", steps[1])
	}

	// Without an end NOTE, the total is the sum of the step times.
	var result LogResult
	addTiming(&result, lines)
	if !near(result.TotalSec, 3723.95) || result.TotalFromSAS {
		t.Errorf("total = %v (fromSAS %v), want 3723.95 (false)", result.TotalSec, result.TotalFromSAS)
	}
}

// TestReportHasChart checks the HTML report contains the run time and SVG bars.
func TestReportHasChart(t *testing.T) {
	results, err := scanFolder("testlogs")
	if err != nil {
		t.Fatal(err)
	}
	reportPath := filepath.Join(t.TempDir(), "report.html")
	if err := writeReport(reportPath, "testlogs", results); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatal(err)
	}
	html := string(data)

	// Total run time of the long log and its slowest step must be on the page.
	for _, want := range []string{"<svg", "6:15.04", "PROC IMPORT  line 31 (program line 7)", "2:14.38"} {
		if !strings.Contains(html, want) {
			t.Errorf("report is missing %q", want)
		}
	}
	// 6 logs: 3 + 3 + 3 + 5 + 2 + 10 (top 10 of 13) = 26 steps,
	// each with a real time bar and a cpu time bar.
	if got := strings.Count(html, `<rect class="real"`); got != 26 {
		t.Errorf("got %d real time bars, want 26", got)
	}
	if got := strings.Count(html, `<rect class="cpu"`); got != 26 {
		t.Errorf("got %d cpu time bars, want 26", got)
	}
}
