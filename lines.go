package main

import (
	// fmt formats numbers as text.
	"fmt"
	// strconv turns text like "13" into a number.
	"strconv"
	// strings has helpers like HasPrefix.
	"strings"
)

// programLineNumbers returns, for every log line, the SAS program line
// number that was printed most recently above it (0 if none yet).
//
// SAS copies the program into the log with a line number on the left:
//
//	13         proc freq data=work.adsl;
//
// Messages that follow (NOTE, WARNING, ERROR) belong to that statement.
func programLineNumbers(lines []string) []int {
	result := make([]int, len(lines))
	current := 0
	for i, line := range lines {
		// Program line numbers only go up. A smaller number is a page
		// header (e.g. "2     The SAS System"), so it is ignored.
		if number := sourceLineNumber(line); number > current {
			current = number
		}
		result[i] = current
	}
	return result
}

// sourceLineNumber returns the program line number if the log line is a
// copy of a program line, or 0 if it is not.
func sourceLineNumber(line string) int {
	// Count the digits at the start of the line.
	digits := 0
	for digits < len(line) && line[digits] >= '0' && line[digits] <= '9' {
		digits++
	}
	if digits == 0 {
		return 0
	}

	// SAS pads the number with spaces, so a program line has at least two
	// spaces (or nothing) after the number. A line like
	// "18452 records created ..." has one space, so it is not a program line.
	rest := line[digits:]
	if rest != "" && !strings.HasPrefix(rest, "  ") {
		return 0
	}

	// strconv.Atoi turns the digits into a number.
	number, err := strconv.Atoi(line[:digits])
	if err != nil {
		return 0
	}
	return number
}

// lineLabel shows a log line number, plus the program line when known,
// e.g. "line 31 (program line 7)".
func lineLabel(logLine, programLine int) string {
	if programLine == 0 {
		return fmt.Sprintf("line %d", logLine)
	}
	return fmt.Sprintf("line %d (program line %d)", logLine, programLine)
}
