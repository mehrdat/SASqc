package main

import (
	// fmt prints text and formats numbers.
	"fmt"
	// regexp finds text patterns (regular expressions), used to find numbers.
	"regexp"
	// strconv turns text like "120" into a number.
	"strconv"
	// strings has helpers like Fields, Join, and HasPrefix.
	"strings"
)

// diffReportFileName is the HTML report written by "sasqc diff".
const diffReportFileName = "diff_report.html"

// The run time counts as "worse" only when the new log is BOTH
// more than 10% slower AND at least 1 second slower (small runs vary a lot).
const (
	slowerPercent = 10.0
	slowerSeconds = 1.0
)

// Message is one ERROR or WARNING line.
type Message struct {
	LineNumber  int    // line in the log file where it appears
	ProgramLine int    // SAS program line of the statement before it (0 if unknown)
	Kind        string // "ERROR" or "WARNING"
	Text        string // the line, with extra spaces removed
}

// DatasetChange compares the observation count of one data set.
type DatasetChange struct {
	Name   string
	OldObs int
	NewObs int
	InOld  bool   // the data set was created in the old log
	InNew  bool   // the data set was created in the new log
	Status string // "same", "more", "fewer", "missing", or "added"
	Worse  bool   // true when this change should be highlighted in red
}

// DiffResult is everything the diff report shows.
type DiffResult struct {
	OldPath, NewPath string

	NewMessages     []Message // in the new log only (worse)
	RemovedMessages []Message // in the old log only (better)

	Datasets []DatasetChange

	Steps []StepChange // run time of each DATA/PROC step

	OldTotal, NewTotal float64 // total run time in seconds
	TimeWorse          bool    // true when the new log is clearly slower

	WorseCount int // how many things got worse in total
}

// StepChange compares the run time of one DATA/PROC step.
type StepChange struct {
	Name         string // e.g. "PROC SORT"
	OldStep      Step   // the step in the old log (empty if not there)
	NewStep      Step   // the step in the new log (empty if not there)
	InOld, InNew bool
	Worse        bool // true when the new step is clearly slower
}

// runDiff compares two log files, prints a short summary, and writes the report.
// It returns ok=false when something got worse.
func runDiff(oldPath, newPath string) (bool, error) {
	// Read both log files.
	oldLines, err := readLines(oldPath)
	if err != nil {
		return false, err
	}
	newLines, err := readLines(newPath)
	if err != nil {
		return false, err
	}

	// Compare them.
	diff := compareLogs(oldLines, newLines)
	diff.OldPath = oldPath
	diff.NewPath = newPath

	// Print a short summary on screen.
	if diff.WorseCount == 0 {
		fmt.Println(colorGreen + "Nothing got worse." + colorReset)
	} else {
		fmt.Printf("%s%d thing(s) got worse.%s\n", colorRed, diff.WorseCount, colorReset)
	}

	// Write the HTML report.
	if err := writeDiffReport(diffReportFileName, diff); err != nil {
		return false, err
	}
	fmt.Println("Report written:", diffReportFileName)
	return diff.WorseCount == 0, nil
}

// compareLogs compares messages, data sets, and run time of two logs.
func compareLogs(oldLines, newLines []string) DiffResult {
	var diff DiffResult

	// 1. ERROR and WARNING lines.
	oldMessages := findMessages(oldLines)
	newMessages := findMessages(newLines)
	diff.NewMessages = messagesOnlyIn(newMessages, oldMessages)
	diff.RemovedMessages = messagesOnlyIn(oldMessages, newMessages)

	// 2. Observation counts per data set.
	diff.Datasets = compareDatasets(findDatasets(oldLines), findDatasets(newLines))

	// 3. Total run time (addTiming also handles logs with no end NOTE).
	var oldResult, newResult LogResult
	addTiming(&oldResult, oldLines)
	addTiming(&newResult, newLines)
	diff.OldTotal = oldResult.TotalSec
	diff.NewTotal = newResult.TotalSec
	diff.TimeWorse = isSlower(diff.OldTotal, diff.NewTotal)

	// 4. Run time of each step.
	diff.Steps = compareSteps(oldResult.Steps, newResult.Steps)

	// Count everything that got worse.
	diff.WorseCount = len(diff.NewMessages)
	for _, d := range diff.Datasets {
		if d.Worse {
			diff.WorseCount++
		}
	}
	if diff.TimeWorse {
		diff.WorseCount++
	}
	for _, step := range diff.Steps {
		if step.Worse {
			diff.WorseCount++
		}
	}
	return diff
}

// findMessages returns every ERROR and WARNING line in the log.
func findMessages(lines []string) []Message {
	var messages []Message
	programLines := programLineNumbers(lines)
	for i, line := range lines {
		kind := ""
		if strings.HasPrefix(line, "ERROR") {
			kind = "ERROR"
		} else if strings.HasPrefix(line, "WARNING") {
			kind = "WARNING"
		}
		if kind == "" {
			continue
		}
		// strings.Fields splits on any spaces; Join puts single spaces back.
		// So "a   b" and "a b" count as the same message.
		text := strings.Join(strings.Fields(line), " ")
		messages = append(messages, Message{LineNumber: i + 1, ProgramLine: programLines[i], Kind: kind, Text: text})
	}
	return messages
}

// messagesOnlyIn returns the messages in "list" that are not in "other".
// The same text can appear several times: if it is 3 times in "list"
// and 1 time in "other", the 2 extra ones are returned.
// Numbers are ignored when matching (see messageKey).
func messagesOnlyIn(list, other []Message) []Message {
	// Count how often each message appears in "other".
	available := map[string]int{}
	for _, m := range other {
		available[messageKey(m.Text)]++
	}

	// Walk through "list"; each match uses up one copy from "other".
	var result []Message
	for _, m := range list {
		key := messageKey(m.Text)
		if available[key] > 0 {
			available[key]--
		} else {
			result = append(result, m)
		}
	}
	return result
}

// numberPattern finds whole numbers like "120" or "3", but not the "1" in
// a name like "AVAL1". \b means "start or end of a word".
// regexp.MustCompile prepares the pattern once, when the program starts.
var numberPattern = regexp.MustCompile(`\b[0-9]+\b`)

// messageKey is the text used to match messages between the two logs.
// Numbers are replaced by "#", so "there were 0 observations" and
// "there were 3 observations" count as the same message.
// The part before the first ":" stays exact, so "ERROR 22-322:" and
// "ERROR 180-322:" stay different messages.
func messageKey(text string) string {
	// strings.Cut splits the text at the first ":" into before and after.
	before, after, found := strings.Cut(text, ":")
	if !found {
		return text
	}
	// ReplaceAllString swaps every number for "#".
	return before + ":" + numberPattern.ReplaceAllString(after, "#")
}

// datasetCount is the observation count of one data set.
type datasetCount struct {
	Name string
	Obs  int
}

// findDatasets reads lines like
//
//	NOTE: The data set WORK.ADSL has 120 observations and 12 variables.
//
// If a data set is written more than once, the LAST count is kept.
// The list keeps the order in which each data set first appears.
func findDatasets(lines []string) []datasetCount {
	var list []datasetCount
	position := map[string]int{} // data set name -> index in list

	for _, line := range lines {
		name, obs, ok := parseDatasetLine(line)
		if !ok {
			continue
		}
		// Update the count if we saw this data set before; else add it.
		if index, seen := position[name]; seen {
			list[index].Obs = obs
		} else {
			position[name] = len(list)
			list = append(list, datasetCount{Name: name, Obs: obs})
		}
	}
	return list
}

// parseDatasetLine gets the name and observation count from one NOTE line.
func parseDatasetLine(line string) (name string, obs int, ok bool) {
	if !strings.HasPrefix(line, "NOTE: The data set ") {
		return "", 0, false
	}
	// Words: [NOTE:] [The] [data] [set] [WORK.ADSL] [has] [120] [observations] ...
	words := strings.Fields(line)
	if len(words) < 8 || words[5] != "has" || words[7] != "observations" {
		return "", 0, false
	}
	// strconv.Atoi turns text into a whole number.
	obs, err := strconv.Atoi(words[6])
	if err != nil {
		return "", 0, false
	}
	// strings.ToUpper so "work.adsl" and "WORK.ADSL" are the same data set.
	return strings.ToUpper(words[4]), obs, true
}

// compareDatasets matches data sets by name and compares their counts.
func compareDatasets(oldList, newList []datasetCount) []DatasetChange {
	var changes []DatasetChange

	// Look up new counts by name.
	newObs := map[string]int{}
	for _, d := range newList {
		newObs[d.Name] = d.Obs
	}

	// Data sets in the old log (found or missing in the new log).
	inOld := map[string]bool{}
	for _, d := range oldList {
		inOld[d.Name] = true
		obs, found := newObs[d.Name]
		changes = append(changes, makeDatasetChange(d.Name, d.Obs, obs, true, found))
	}

	// Data sets that only the new log creates.
	for _, d := range newList {
		if !inOld[d.Name] {
			changes = append(changes, makeDatasetChange(d.Name, 0, d.Obs, false, true))
		}
	}
	return changes
}

// makeDatasetChange decides the status of one data set and whether it is worse.
func makeDatasetChange(name string, oldObs, newObs int, inOld, inNew bool) DatasetChange {
	change := DatasetChange{Name: name, OldObs: oldObs, NewObs: newObs, InOld: inOld, InNew: inNew}

	switch {
	case !inNew:
		// The new run did not create this data set at all.
		change.Status = "missing"
		change.Worse = true
	case !inOld:
		change.Status = "added"
		// A new data set that is empty is suspicious.
		change.Worse = newObs == 0
	case newObs < oldObs:
		// Fewer rows usually means records were lost.
		change.Status = "fewer"
		change.Worse = true
	case newObs > oldObs:
		change.Status = "more"
	default:
		change.Status = "same"
	}
	return change
}

// isSlower reports whether the new run time is clearly slower than the old one.
func isSlower(oldSec, newSec float64) bool {
	extra := newSec - oldSec
	if extra < slowerSeconds {
		return false
	}
	// If the old time is 0, any time above slowerSeconds counts as slower.
	if oldSec == 0 {
		return true
	}
	return extra/oldSec*100 > slowerPercent
}

// percentChange returns how much "new" differs from "old" in percent.
func percentChange(oldValue, newValue float64) float64 {
	if oldValue == 0 {
		return 0
	}
	return (newValue - oldValue) / oldValue * 100
}

// compareSteps matches steps between the two logs and compares their run times.
// Steps are matched by name and position: the 2nd "PROC SORT" in the old log
// is compared with the 2nd "PROC SORT" in the new log.
func compareSteps(oldSteps, newSteps []Step) []StepChange {
	var changes []StepChange

	// Give each old step a key like "PROC SORT#2" (2nd PROC SORT).
	oldByKey := map[string]Step{}
	for _, key := range stepKeys(oldSteps) {
		oldByKey[key.Key] = key.Step
	}

	// Steps in the new log, in new-log order (found or not in the old log).
	inNew := map[string]bool{}
	for _, key := range stepKeys(newSteps) {
		inNew[key.Key] = true
		oldStep, found := oldByKey[key.Key]
		change := StepChange{Name: key.Step.Name, OldStep: oldStep, NewStep: key.Step, InOld: found, InNew: true}
		change.Worse = found && isSlower(oldStep.RealSec, key.Step.RealSec)
		changes = append(changes, change)
	}

	// Steps that only the old log has.
	for _, key := range stepKeys(oldSteps) {
		if !inNew[key.Key] {
			changes = append(changes, StepChange{Name: key.Step.Name, OldStep: key.Step, InOld: true})
		}
	}
	return changes
}

// keyedStep is a step together with its matching key, e.g. "PROC SORT#2".
type keyedStep struct {
	Key  string
	Step Step
}

// stepKeys gives every step a key made of its name and how many times
// that name has appeared so far: "DATA#1", "PROC SORT#1", "DATA#2", ...
func stepKeys(steps []Step) []keyedStep {
	var result []keyedStep
	seen := map[string]int{}
	for _, step := range steps {
		seen[step.Name]++
		key := fmt.Sprintf("%s#%d", step.Name, seen[step.Name])
		result = append(result, keyedStep{Key: key, Step: step})
	}
	return result
}
