// sasqc scans SAS .log files and reports problems.
//
// Usage:
//
//	sasqc <logfile>
//	sasqc <folder>
//	sasqc diff <old.log> <new.log>
//	sasqc watch <folder> [--study NAME]
//	sasqc master <folder> [--study NAME]
package main

import (
	// bufio reads a file line by line without loading it all at once.
	"bufio"
	// fmt prints text to the screen.
	"fmt"
	// os gives access to command-line arguments, files, and exit codes.
	"os"
	// path/filepath builds file paths that work on both Windows and Linux.
	"path/filepath"
	// strings has helpers like HasPrefix, Contains, and ToLower.
	"strings"
)

// ============================================================
// RULES TABLE
// To add a new check, add one line to this table.
//
//	Severity:   "HIGH", "MEDIUM", or "LOW"
//	Name:       short label shown in the summary
//	StartsWith: the log line must start with this text (exact case)
//	Contains:   the log line must also contain this text
//	            (case does not matter; leave "" to skip this check)
//
// Rules are checked from top to bottom. The FIRST rule that
// matches a line wins, so put more specific rules higher up.
// ============================================================
var rules = []Rule{
	{Severity: "HIGH", Name: "Error", StartsWith: "ERROR", Contains: ""},
	{Severity: "MEDIUM", Name: "Warning", StartsWith: "WARNING", Contains: ""},
	{Severity: "MEDIUM", Name: "MERGE repeats of BY", StartsWith: "NOTE:", Contains: "repeats of BY"},
	{Severity: "MEDIUM", Name: "Uninitialized variable", StartsWith: "NOTE:", Contains: "uninitialized"},
	{Severity: "MEDIUM", Name: "Invalid data", StartsWith: "NOTE:", Contains: "invalid numeric data"},
	{Severity: "MEDIUM", Name: "Invalid data", StartsWith: "NOTE:", Contains: "invalid data for"},
	{Severity: "LOW", Name: "Char/numeric conversion", StartsWith: "NOTE:", Contains: "values have been converted"},
	{Severity: "LOW", Name: "Missing values generated", StartsWith: "NOTE:", Contains: "missing values were generated"},
	{Severity: "LOW", Name: "Zero observations", StartsWith: "NOTE:", Contains: " 0 observations"},
}

// Rule describes one thing to look for in a SAS log line.
type Rule struct {
	Severity   string
	Name       string
	StartsWith string
	Contains   string
}

// Finding is one log line that matched a rule.
type Finding struct {
	LineNumber int
	Text       string
	Rule       Rule
	Help       *Explanation // cause and fix for ERROR lines (nil if unknown)

	// ProgramLine is the SAS program line number (from the left margin of
	// the log) of the statement just before this line; 0 if unknown.
	ProgramLine int
}

// ANSI color codes. Most terminals (Linux, Windows 10+) show these as colors.
const (
	colorRed    = "\033[31m"
	colorYellow = "\033[33m"
	colorCyan   = "\033[36m"
	colorGreen  = "\033[32m"
	colorBold   = "\033[1m"
	colorReset  = "\033[0m"
)

// reportFileName is the HTML report written when scanning a folder.
const reportFileName = "qc_report.html"

// usageText explains how to run the program.
const usageText = `Usage:
  sasqc <logfile>                 print a summary of one log
  sasqc <folder>                  scan all .log files, write ` + reportFileName + ` in that folder
  sasqc diff <old.log> <new.log>  compare two logs, write ` + diffReportFileName + `
  sasqc master <folder>           update the master file <study>_master.xlsx (+ .html) in that folder
  sasqc watch <folder>            keep running, update the report and the master file
                                  when a log changes (Ctrl+C stops)

  Option for master and watch:
    --study NAME                  study name used in the file names (default: the folder's name)

  To scan a folder that is named "diff", "watch", or "master", write: sasqc ./diff

Exit codes:
  0  everything passed (or nothing got worse)
  1  wrong arguments, or a file could not be read
  2  a log FAILED (or the diff found something worse)`

// Exit codes, so batch jobs and scripts can check the result.
const (
	exitOK      = 0 // all passed
	exitError   = 1 // usage or file error
	exitProblem = 2 // a log failed, or the diff got worse
)

// main is where the program starts.
func main() {
	// Split the arguments into words and the --study option.
	// os.Args holds the program name followed by the arguments.
	words, study, err := parseArgs(os.Args[1:])
	if err != nil {
		fmt.Println("Error:", err)
		fmt.Println(usageText)
		os.Exit(exitError)
	}

	// Commands with a name come first; --study only works with watch and master.
	switch {
	case len(words) == 3 && words[0] == "diff" && study == "":
		exit(runDiff(words[1], words[2]))
	case len(words) == 2 && words[0] == "watch":
		exit(true, runWatch(words[1], study))
	case len(words) == 2 && words[0] == "master":
		exit(runMaster(words[1], study))
	case len(words) == 1 && study == "":
		exit(runPath(words[0]))
	}

	// Anything else: show how to use the program.
	fmt.Println(usageText)
	os.Exit(exitError)
}

// parseArgs takes out "--study NAME" (or "--study=NAME") and returns
// the other words in order, plus the study name ("" if not given).
func parseArgs(args []string) ([]string, string, error) {
	var words []string
	study := ""
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--study":
			// The name is the next word.
			if i+1 >= len(args) || args[i+1] == "" {
				return nil, "", fmt.Errorf("--study needs a name, e.g. --study ABC123")
			}
			study = args[i+1]
			i++
		case strings.HasPrefix(arg, "--study="):
			study = strings.TrimPrefix(arg, "--study=")
		default:
			words = append(words, arg)
		}
	}
	return words, study, nil
}

// runPath scans one log file (summary on screen) or one folder (HTML report).
func runPath(path string) (bool, error) {
	// os.Stat returns information about a file or folder, such as IsDir.
	info, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	if info.IsDir() {
		return runFolder(path)
	}
	return runFile(path)
}

// exit stops the program with the right exit code.
// ok is false when a log failed or the diff found something worse.
func exit(ok bool, err error) {
	if err != nil {
		fmt.Println("Error:", err)
		os.Exit(exitError)
	}
	if !ok {
		os.Exit(exitProblem)
	}
	os.Exit(exitOK)
}

// runFile scans one log file and prints the colored summary.
// It returns ok=false when the log fails (any HIGH or MEDIUM finding).
func runFile(fileName string) (bool, error) {
	// Read every line of the log file.
	lines, err := readLines(fileName)
	if err != nil {
		return false, err
	}

	// Find problems and print the summary.
	findings := findIssues(lines)
	printSummary(fileName, findings)
	return summarize(fileName, findings).Passed, nil
}

// runFolder scans all .log files in a folder and writes the HTML report
// into that same folder. It returns ok=false when any log fails.
func runFolder(folder string) (bool, error) {
	// Scan every log file in the folder and its subfolders.
	results, err := scanFolder(folder)
	if err != nil {
		return false, err
	}

	// Print one short line per log file.
	for _, r := range results {
		if r.Passed {
			fmt.Println(colorGreen + "PASS" + colorReset + "  " + r.Path)
		} else {
			fmt.Println(colorRed + "FAIL" + colorReset + "  " + r.Path)
		}
	}

	// Write the HTML report inside the scanned folder.
	// filepath.Join puts folder and file name together with the right slash.
	reportPath := filepath.Join(folder, reportFileName)
	err = writeReport(reportPath, folder, results)
	if err != nil {
		return false, err
	}
	passed := countPassed(results)
	fmt.Printf("\n%d of %d passed. Report written: %s\n", passed, len(results), reportPath)
	return passed == len(results), nil
}

// readLines opens a file and returns all its lines.
func readLines(fileName string) ([]string, error) {
	// os.Open opens a file for reading.
	file, err := os.Open(fileName)
	if err != nil {
		return nil, err
	}
	// defer runs file.Close() when this function ends.
	defer file.Close()

	// bufio.NewScanner reads the file one line at a time.
	scanner := bufio.NewScanner(file)
	// Allow very long lines (up to 1 MB) instead of the 64 KB default.
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	// Collect each line, removing a Windows "\r" at the end if present.
	var lines []string
	for scanner.Scan() {
		// strings.TrimRight removes the listed characters from the end.
		line := strings.TrimRight(scanner.Text(), "\r")
		lines = append(lines, line)
	}
	return lines, scanner.Err()
}

// findIssues checks every line against the rules table.
func findIssues(lines []string) []Finding {
	var findings []Finding
	// For every log line, the SAS program line it belongs to.
	programLines := programLineNumbers(lines)
	// Loop over lines; i starts at 0, but log line numbers start at 1.
	for i, line := range lines {
		rule, found := matchRule(line)
		if found {
			finding := Finding{LineNumber: i + 1, Text: line, Rule: rule, ProgramLine: programLines[i]}
			// ERROR lines get a plain-English explanation from errors.json.
			if strings.HasPrefix(line, "ERROR") {
				finding.Help = explain(line)
			}
			findings = append(findings, finding)
		}
	}
	return findings
}

// matchRule returns the first rule that matches the line, if any.
func matchRule(line string) (Rule, bool) {
	// Lowercase copy of the line, so "Contains" ignores case.
	// strings.ToLower turns all letters into lowercase.
	lowerLine := strings.ToLower(line)

	for _, rule := range rules {
		// strings.HasPrefix checks how a string starts.
		if !strings.HasPrefix(line, rule.StartsWith) {
			continue
		}
		// strings.Contains checks if one string is inside another.
		if strings.Contains(lowerLine, strings.ToLower(rule.Contains)) {
			return rule, true
		}
	}
	return Rule{}, false
}

// printSummary prints the counts and the list of findings.
func printSummary(fileName string, findings []Finding) {
	// Print the header.
	fmt.Println(colorBold + "sasqc report: " + fileName + colorReset)
	fmt.Println()

	// Count findings per severity.
	counts := map[string]int{}
	for _, f := range findings {
		counts[f.Rule.Severity]++
	}

	// Print the counts, each in its own color.
	for _, severity := range []string{"HIGH", "MEDIUM", "LOW"} {
		fmt.Printf("  %s%-6s%s %d\n", colorFor(severity), severity, colorReset, counts[severity])
	}
	fmt.Println()

	// If nothing was found, say so and stop.
	if len(findings) == 0 {
		fmt.Println(colorGreen + "No issues found." + colorReset)
		return
	}

	// Print findings grouped by severity: HIGH first, then MEDIUM, then LOW.
	for _, severity := range []string{"HIGH", "MEDIUM", "LOW"} {
		for _, f := range findings {
			if f.Rule.Severity == severity {
				printFinding(f)
			}
		}
	}
}

// printFinding prints one finding on one line.
func printFinding(f Finding) {
	// %-6s pads the text to 6 characters; %-24s pads the line text to 24.
	fmt.Printf("%s[%-6s]%s %-24s %s\n",
		colorFor(f.Rule.Severity), f.Rule.Severity, colorReset, lineLabel(f.LineNumber, f.ProgramLine), f.Text)

	// Under an ERROR, show the plain-English cause and fix (if known).
	if f.Help != nil {
		fmt.Println("         Cause: " + f.Help.Cause)
		fmt.Println("         Fix:   " + f.Help.Fix)
	}
}

// colorFor returns the color code for a severity.
func colorFor(severity string) string {
	switch severity {
	case "HIGH":
		return colorRed
	case "MEDIUM":
		return colorYellow
	case "LOW":
		return colorCyan
	}
	return colorReset
}
