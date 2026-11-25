package main

import (
	// os reads the report file back.
	"os"
	// path/filepath builds file paths for Windows and Linux.
	"path/filepath"
	// strings helpers check the text.
	"strings"
	"testing"
)

// TestErrorsJSONIsComplete checks errors.json has 15 entries with every field filled.
func TestErrorsJSONIsComplete(t *testing.T) {
	if len(explanations) != 15 {
		t.Errorf("got %d explanations, want 15", len(explanations))
	}
	for i, e := range explanations {
		if e.Pattern == "" || e.Cause == "" || e.Fix == "" || e.Example == "" {
			t.Errorf("entry %d (%q) has an empty field", i, e.Pattern)
		}
	}
}

// TestExplainKnownErrors checks the five required messages are explained.
func TestExplainKnownErrors(t *testing.T) {
	// Each line must match the entry whose pattern is given.
	cases := map[string]string{
		"ERROR 22-322: Syntax error, expecting one of the following: a name, ;.":   "ERROR 22-322",
		"ERROR 180-322: Statement is not valid or it is used out of proper order.": "ERROR 180-322",
		"ERROR: Variable AEDUR not found.":                                         "ERROR: Variable * not found",
		"ERROR: File STUDY.AEX.DATA does not exist.":                               "ERROR: File * does not exist",
		"ERROR: Libref STUDY is not assigned.":                                     "ERROR: Libref * is not assigned",
		"ERROR: Physical file does not exist, /projects/demo/raw/x.csv.":           "ERROR: Physical file does not exist",
		"ERROR: Variable VISITNUM has been defined as both character and numeric.": "ERROR: Variable * has been defined as both character and numeric",
	}
	for line, wantPattern := range cases {
		got := explain(line)
		if got == nil {
			t.Errorf("no explanation for %q", line)
			continue
		}
		if got.Pattern != wantPattern {
			t.Errorf("%q matched %q, want %q", line, got.Pattern, wantPattern)
		}
	}

	// An unknown message gets no explanation.
	if explain("ERROR: Something nobody has seen before.") != nil {
		t.Error("unknown error should have no explanation")
	}
}

// TestMatchPattern checks the "*" wildcard and case-insensitive matching.
func TestMatchPattern(t *testing.T) {
	cases := []struct {
		line, pattern string
		want          bool
	}{
		{"ERROR: Variable AEDUR not found.", "variable * not found", true},
		{"error: variable x not found", "Variable * not found", true},
		{"ERROR: not found Variable", "variable * not found", false}, // wrong order
		{"ERROR 22-322: Syntax error", "ERROR 22-322", true},
		{"ERROR 22-3222: other", "ERROR 180-322", false},
	}
	for _, c := range cases {
		if got := matchPattern(c.line, c.pattern); got != c.want {
			t.Errorf("matchPattern(%q, %q) = %v, want %v", c.line, c.pattern, got, c.want)
		}
	}
}

// TestReportShowsExplanation checks every ERROR in 02_error.log is explained in the report.
func TestReportShowsExplanation(t *testing.T) {
	results, err := scanFolder("testlogs")
	if err != nil {
		t.Fatal(err)
	}

	// All 4 ERRORs in 02_error.log must have an explanation.
	for _, r := range results {
		if r.Path != "02_error.log" {
			continue
		}
		for _, f := range r.Findings {
			if strings.HasPrefix(f.Text, "ERROR") && f.Help == nil {
				t.Errorf("no explanation for %q", f.Text)
			}
		}
	}

	// The report must show the cause text.
	reportPath := filepath.Join(t.TempDir(), "report.html")
	if err := writeReport(reportPath, "testlogs", results); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "Run PROC CONTENTS on the input data set") {
		t.Error("report does not show the explanation for 'Variable not found'")
	}
}
