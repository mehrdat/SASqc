package main

import (
	// io/fs describes files and folders; WalkDir uses its DirEntry type.
	"io/fs"
	// path/filepath builds file paths that work on both Windows and Linux.
	"path/filepath"
	// sort puts lists in order.
	"sort"
	// strings has helpers like HasPrefix and ToLower.
	"strings"
)

// LogResult holds the scan result for one log file.
type LogResult struct {
	Path     string    // file path relative to the scanned folder
	Findings []Finding // every line that matched a rule
	Errors   int       // number of ERROR lines
	Warnings int       // number of WARNING lines
	Notes    int       // number of risky NOTE lines
	Passed   bool      // true when there is no HIGH or MEDIUM finding

	Steps        []Step  // every DATA/PROC step with its times
	TotalSec     float64 // total run time in seconds
	TotalFromSAS bool    // true: total read from "The SAS System used"; false: sum of steps

	ReadError string // not empty when the file could not be read
}

// scanFolder scans every .log file in a folder and its subfolders.
func scanFolder(folder string) ([]LogResult, error) {
	// Find all log files first.
	files, err := findLogFiles(folder)
	if err != nil {
		return nil, err
	}

	// Scan each file and keep its result.
	var results []LogResult
	for _, file := range files {
		// filepath.Rel gives the path relative to the folder (shorter to show).
		shortPath, err := filepath.Rel(folder, file)
		if err != nil {
			shortPath = file
		}

		// A file that cannot be read (locked, no permission) becomes a FAIL row.
		lines, err := readLines(file)
		if err != nil {
			results = append(results, LogResult{Path: shortPath, Passed: false, ReadError: err.Error()})
			continue
		}

		// Find issues, then add the step times.
		result := summarize(shortPath, findIssues(lines))
		addTiming(&result, lines)
		results = append(results, result)
	}
	return results, nil
}

// findLogFiles returns all files ending in .log, sorted by path.
func findLogFiles(folder string) ([]string, error) {
	var files []string

	// filepath.WalkDir visits every file and subfolder under "folder"
	// and calls the function below once for each one.
	err := filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
		// Stop if a folder cannot be read.
		if err != nil {
			return err
		}
		// Keep files whose extension is .log (any case, e.g. .LOG on Windows).
		// filepath.Ext returns the extension, such as ".log".
		if !entry.IsDir() && strings.ToLower(filepath.Ext(path)) == ".log" {
			files = append(files, path)
		}
		return nil
	})

	// sort.Strings puts the paths in alphabetical order.
	sort.Strings(files)
	return files, err
}

// summarize counts the findings of one file and decides PASS or FAIL.
func summarize(path string, findings []Finding) LogResult {
	result := LogResult{Path: path, Findings: findings, Passed: true}

	for _, f := range findings {
		// Count by the kind of log line: ERROR, WARNING, or NOTE.
		switch {
		case strings.HasPrefix(f.Text, "ERROR"):
			result.Errors++
		case strings.HasPrefix(f.Text, "WARNING"):
			result.Warnings++
		default:
			result.Notes++
		}

		// Any HIGH or MEDIUM finding makes the file FAIL.
		if f.Rule.Severity == "HIGH" || f.Rule.Severity == "MEDIUM" {
			result.Passed = false
		}
	}
	return result
}

// countPassed returns how many log files passed.
func countPassed(results []LogResult) int {
	passed := 0
	for _, r := range results {
		if r.Passed {
			passed++
		}
	}
	return passed
}

// addTiming fills in the step times and total run time of one log.
func addTiming(result *LogResult, lines []string) {
	steps, total, found := parseSteps(lines)
	result.Steps = steps
	result.TotalSec = total
	result.TotalFromSAS = found

	// No end-of-session NOTE (log cut short?): add up the step times instead.
	if !found {
		for _, step := range steps {
			result.TotalSec += step.RealSec
		}
	}
}
