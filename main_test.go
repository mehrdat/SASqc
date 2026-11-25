package main

// testing is Go's built-in test package; "go test" runs every TestXxx function.
import "testing"

// TestMatchRule checks single lines against the rules table.
func TestMatchRule(t *testing.T) {
	// Each case: a log line and the severity we expect ("" means no match).
	cases := []struct {
		line     string
		severity string
	}{
		{"ERROR: Variable AEDUR not found.", "HIGH"},
		{"ERROR 22-322: Syntax error, expecting one of the following: a name.", "HIGH"},
		{"WARNING: Apparent symbolic reference CUTOF not resolved.", "MEDIUM"},
		{"NOTE: Variable basevalue is uninitialized.", "MEDIUM"},
		{"NOTE: MERGE statement has more than one data set with repeats of BY values.", "MEDIUM"},
		{"NOTE: Character values have been converted to numeric values at the places given by: (Line):(Column).", "LOW"},
		{"NOTE: Invalid numeric data, lborres='NEG' , at line 7 column 13.", "MEDIUM"},
		{"NOTE: Missing values were generated as a result of performing an operation on missing values.", "LOW"},
		{"NOTE: The data set WORK.X has 0 observations and 5 variables.", "LOW"},
		{"NOTE: The data set WORK.ADSL has 120 observations and 12 variables.", ""},
		{"STUDYID=DEMO01 USUBJID=DEMO01-1004 _ERROR_=1 _N_=37", ""},
		{"9          %put ERROR: this is source code, not a message;", ""},
	}

	// Run each case and compare the result with what we expect.
	for _, c := range cases {
		rule, found := matchRule(c.line)
		got := ""
		if found {
			got = rule.Severity
		}
		if got != c.severity {
			t.Errorf("line %q: got %q, want %q", c.line, got, c.severity)
		}
	}
}

// TestTestLogs runs the scanner on each file in testlogs/ and checks the counts.
func TestTestLogs(t *testing.T) {
	// Expected number of HIGH, MEDIUM, and LOW findings per file.
	cases := []struct {
		file                string
		high, medium, lowCt int
	}{
		{"testlogs/01_clean.log", 0, 0, 0},
		{"testlogs/02_error.log", 4, 1, 0},
		{"testlogs/03_warning.log", 0, 3, 0},
		{"testlogs/04_uninit_merge.log", 0, 4, 1},
		{"testlogs/05_char_to_num.log", 0, 2, 2},
		{"testlogs/06_long_run.log", 0, 0, 0},
	}

	for _, c := range cases {
		// Read and scan the file.
		lines, err := readLines(c.file)
		if err != nil {
			t.Fatalf("cannot read %s: %v", c.file, err)
		}
		findings := findIssues(lines)

		// Count findings per severity.
		counts := map[string]int{}
		for _, f := range findings {
			counts[f.Rule.Severity]++
		}

		// Compare with the expected numbers.
		if counts["HIGH"] != c.high || counts["MEDIUM"] != c.medium || counts["LOW"] != c.lowCt {
			t.Errorf("%s: got HIGH=%d MEDIUM=%d LOW=%d, want %d/%d/%d",
				c.file, counts["HIGH"], counts["MEDIUM"], counts["LOW"], c.high, c.medium, c.lowCt)
		}
	}
}
