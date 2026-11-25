package main

import (
	// fmt formats numbers as text.
	"fmt"
	// sort puts lists in order.
	"sort"
	// strconv turns text like "1.23" into numbers.
	"strconv"
	// strings has helpers like HasPrefix, TrimSpace, and Split.
	"strings"
)

// Step is one DATA or PROC step with its run times.
type Step struct {
	Name        string  // for example "DATA" or "PROC SORT"
	LineNumber  int     // log line of the "... used" NOTE
	ProgramLine int     // SAS program line of the step's last statement (0 if unknown)
	RealSec     float64 // real (wall clock) time in seconds
	CPUSec      float64 // cpu time in seconds
}

// maxTimingLines is how far below a "used" NOTE we look for the times.
// With OPTIONS FULLSTIMER, SAS prints extra lines (memory, etc.) in between.
const maxTimingLines = 15

// parseSteps finds every DATA/PROC step and its times in the log lines.
// It also returns the total run time from "NOTE: The SAS System used:"
// (found is false when the log has no such line, e.g. a log cut short).
func parseSteps(lines []string) (steps []Step, total float64, found bool) {
	programLines := programLineNumbers(lines)
	for i, line := range lines {
		// The end-of-session NOTE gives the total run time.
		if strings.HasPrefix(line, "NOTE: The SAS System used") {
			total, _ = readTimes(lines, i)
			found = true
			continue
		}

		// Other "used" NOTEs are DATA or PROC steps.
		name := stepName(line)
		if name == "" {
			continue
		}
		realSec, cpuSec := readTimes(lines, i)
		steps = append(steps, Step{Name: name, LineNumber: i + 1, ProgramLine: programLines[i], RealSec: realSec, CPUSec: cpuSec})
	}
	return steps, total, found
}

// stepName returns "DATA" or "PROC xxx" for a step timing NOTE, else "".
//
//	NOTE: DATA statement used (Total process time):
//	NOTE: PROCEDURE SORT used (Total process time):
func stepName(line string) string {
	if strings.HasPrefix(line, "NOTE: DATA statement used") {
		return "DATA"
	}
	if strings.HasPrefix(line, "NOTE: PROCEDURE ") {
		// Take the word(s) between "PROCEDURE " and " used".
		rest := strings.TrimPrefix(line, "NOTE: PROCEDURE ")
		// strings.Index returns the position of " used", or -1 if missing.
		end := strings.Index(rest, " used")
		if end > 0 {
			return "PROC " + rest[:end]
		}
	}
	return ""
}

// readTimes reads "real time" and "cpu time" from the lines after line i.
func readTimes(lines []string, i int) (realSec, cpuSec float64) {
	// Look at the next few lines, but never past the end of the file.
	for j := i + 1; j < len(lines) && j <= i+maxTimingLines; j++ {
		// strings.TrimSpace removes spaces at both ends.
		text := strings.TrimSpace(lines[j])

		// A blank line or a new NOTE means the timing block is over.
		if text == "" || strings.HasPrefix(text, "NOTE:") {
			break
		}
		// HasPrefix (not Contains), so "user cpu time" is not mistaken for "cpu time".
		if strings.HasPrefix(text, "real time") {
			realSec, _ = parseDuration(strings.TrimPrefix(text, "real time"))
		}
		if strings.HasPrefix(text, "cpu time") {
			cpuSec, _ = parseDuration(strings.TrimPrefix(text, "cpu time"))
		}
	}
	return realSec, cpuSec
}

// parseDuration turns a SAS time into seconds. Accepted forms:
//
//	"1.23 seconds"   -> 1.23
//	"1:02.45"        -> 62.45      (minutes:seconds)
//	"1:02:03.45"     -> 3723.45    (hours:minutes:seconds)
func parseDuration(text string) (float64, bool) {
	// Remove spaces and the word "seconds" (or "second").
	text = strings.TrimSpace(text)
	text = strings.TrimSuffix(text, "seconds")
	text = strings.TrimSuffix(text, "second")
	text = strings.TrimSpace(text)

	// strings.Split cuts "1:02:03.45" into ["1", "02", "03.45"].
	parts := strings.Split(text, ":")
	if len(parts) > 3 {
		return 0, false
	}

	// Each part is worth 60 times the part to its right.
	total := 0.0
	for _, part := range parts {
		// strconv.ParseFloat reads a decimal number from text.
		value, err := strconv.ParseFloat(part, 64)
		if err != nil {
			return 0, false
		}
		total = total*60 + value
	}
	return total, true
}

// formatDuration turns seconds into short text like "0.39 s" or "2:14.38".
func formatDuration(sec float64) string {
	// Under one minute: show seconds.
	if sec < 60 {
		return fmt.Sprintf("%.2f s", sec)
	}
	// Split into hours, minutes, and the seconds left over.
	hours := int(sec) / 3600
	minutes := (int(sec) % 3600) / 60
	seconds := sec - float64(hours*3600+minutes*60)
	// %05.2f pads seconds to "03.45" so it always has two digits.
	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%05.2f", hours, minutes, seconds)
	}
	return fmt.Sprintf("%d:%05.2f", minutes, seconds)
}

// slowestSteps returns up to n steps with the longest real time, slowest first.
func slowestSteps(steps []Step, n int) []Step {
	// Copy the list so the original order is not changed.
	sorted := make([]Step, len(steps))
	copy(sorted, steps)

	// sort.SliceStable sorts with our own rule; equal times keep log order.
	sort.SliceStable(sorted, func(a, b int) bool {
		return sorted[a].RealSec > sorted[b].RealSec
	})

	// Keep only the first n.
	if len(sorted) > n {
		sorted = sorted[:n]
	}
	return sorted
}
