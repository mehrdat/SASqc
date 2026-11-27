package main

// This file keeps the study's master file: one Excel file with one row per
// program (log health + what people typed about QC) and a history of every run.

import (
	// errors.Is checks what kind of error happened.
	"errors"
	// fmt builds messages.
	"fmt"
	// io/fs has the "file does not exist" error.
	"io/fs"
	// os reads file information and renames files.
	"os"
	// path/filepath builds file paths that work on both Windows and Linux.
	"path/filepath"
	// sort puts lists in order.
	"sort"
	// strconv turns text into numbers.
	"strconv"
	// strings has helpers like TrimSuffix and ToLower.
	"strings"
	// time formats log time stamps and Excel dates.
	"time"
)

// Program is one row of the "Programs" sheet.
type Program struct {
	// Filled by sasqc from the logs.
	Name     string // log path inside the folder, without ".log", with "/" (e.g. "sub/t_demog")
	Log      string // PASS, FAIL, not finished, log missing, read error
	Errors   int
	Warnings int
	Notes    int
	Runs     int    // how many runs are in the run history
	LastRun  string // time of the newest run, e.g. "2026-11-25 10:42:05"
	RunTime  string // run time of the newest run, e.g. "0:41.00"

	// Typed by people in Excel.
	QCStatus string
	QCNote   string
	Who      string
	Date     string

	Extra map[string]string // columns people added themselves: header -> text
}

// Run is one row of the "Run history" sheet.
type Run struct {
	When     string // log time stamp, e.g. "2026-11-25 10:42:05"
	Program  string
	Log      string
	Errors   int
	Warnings int
	Notes    int
	RunTime  string
	Size     int64 // log size in bytes when this run was recorded
}

// Master is everything in the master file.
type Master struct {
	Study         string
	Programs      []Program
	Runs          []Run
	ExtraHeaders  []string // extra "Programs" columns people added, in their order
	DroppedSheets []string // other sheets people added (they are not kept)
}

// Sheet names and column headers of the master file.
const (
	programsSheet = "Programs"
	runsSheet     = "Run history"
)

var programHeader = []string{"Program", "Log", "Errors", "Warnings", "Notes", "Runs", "Last run", "Run time", "QC status", "QC note", "Who", "Date"}
var runHeader = []string{"Date/time", "Program", "Log", "Errors", "Warnings", "Notes", "Run time", "Log size"}

// programAutoCols: the first 8 "Programs" columns are filled by sasqc.
const programAutoCols = 8

// qcStatuses are the choices in the "QC status" drop-down.
var qcStatuses = []string{"Not started", "In QC", "Differences", "Final"}

// timeLayout is how run times are written: to the second, so the same
// log time is always the same text.
const timeLayout = "2006-01-02 15:04:05"

// studyName returns the study name: the --study value, or the folder's name.
func studyName(folder, flagValue string) string {
	if flagValue != "" {
		return flagValue
	}
	// filepath.Abs turns "." or "logs/" into a full path, so Base gives a real name.
	full, err := filepath.Abs(folder)
	if err != nil {
		full = folder
	}
	return filepath.Base(full)
}

// masterPaths returns the master Excel file and the master page in the folder.
func masterPaths(folder, study string) (string, string) {
	xlsxPath := filepath.Join(folder, study+"_master.xlsx")
	htmlPath := filepath.Join(folder, study+"_master.html")
	return xlsxPath, htmlPath
}

// loadMaster reads the master file. A missing file gives an empty Master.
// A file that exists but cannot be read gives an error: the caller must then
// NOT write the file, or everything people typed would be lost.
func loadMaster(path string) (Master, error) {
	// No file yet: start fresh.
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return Master{}, nil
	}

	// Read all sheets; the "Programs" sheet must be there.
	sheets, err := readXLSX(path)
	if err != nil {
		return Master{}, err
	}
	rows, found := sheets[programsSheet]
	if !found || len(rows) == 0 {
		return Master{}, fmt.Errorf("%s has no %q sheet", path, programsSheet)
	}

	// Turn the rows back into programs and runs.
	m := Master{}
	if err := loadPrograms(&m, rows); err != nil {
		return Master{}, fmt.Errorf("%s: %w", path, err)
	}
	loadRuns(&m, sheets[runsSheet])
	for name := range sheets {
		if name != programsSheet && name != runsSheet {
			m.DroppedSheets = append(m.DroppedSheets, name)
		}
	}
	sort.Strings(m.DroppedSheets)
	return m, nil
}

// loadPrograms reads the "Programs" rows. Columns are found by their header text.
func loadPrograms(m *Master, rows [][]string) error {
	// Find each column by its header; remember headers people added.
	column := headerIndex(rows[0])
	if _, found := column["Program"]; !found {
		return fmt.Errorf("the %q sheet has no \"Program\" column", programsSheet)
	}
	m.ExtraHeaders = extraHeaders(rows[0])

	// One program per row; rows without a program name are skipped.
	for _, row := range rows[1:] {
		get := func(name string) string { return valueAt(row, column, name) }
		if get("Program") == "" {
			continue
		}
		p := Program{
			Name: get("Program"), Log: get("Log"),
			Errors: toInt(get("Errors")), Warnings: toInt(get("Warnings")), Notes: toInt(get("Notes")),
			Runs: toInt(get("Runs")), LastRun: get("Last run"), RunTime: get("Run time"),
			QCStatus: get("QC status"), QCNote: get("QC note"), Who: get("Who"), Date: dateText(get("Date")),
			Extra: map[string]string{},
		}
		for _, header := range m.ExtraHeaders {
			p.Extra[header] = get(header)
		}
		m.Programs = append(m.Programs, p)
	}
	return nil
}

// loadRuns reads the "Run history" rows (the sheet may be missing).
func loadRuns(m *Master, rows [][]string) {
	if len(rows) == 0 {
		return
	}
	column := headerIndex(rows[0])
	for _, row := range rows[1:] {
		get := func(name string) string { return valueAt(row, column, name) }
		if get("Program") == "" || get("Date/time") == "" {
			continue
		}
		m.Runs = append(m.Runs, Run{
			When: get("Date/time"), Program: get("Program"), Log: get("Log"),
			Errors: toInt(get("Errors")), Warnings: toInt(get("Warnings")), Notes: toInt(get("Notes")),
			RunTime: get("Run time"), Size: int64(toInt(get("Log size"))),
		})
	}
}

// headerIndex maps each header text to its column number.
func headerIndex(header []string) map[string]int {
	index := map[string]int{}
	for i, name := range header {
		// strings.TrimSpace removes spaces people may have typed around a header.
		name = strings.TrimSpace(name)
		if _, taken := index[name]; !taken && name != "" {
			index[name] = i
		}
	}
	return index
}

// extraHeaders returns headers that are not one of the standard columns.
func extraHeaders(header []string) []string {
	known := map[string]bool{}
	for _, name := range programHeader {
		known[name] = true
	}
	var extra []string
	for _, name := range header {
		name = strings.TrimSpace(name)
		if name != "" && !known[name] {
			extra = append(extra, name)
			known[name] = true // a repeated header is kept once
		}
	}
	return extra
}

// valueAt returns the cell under the given header, or "" if there is none.
func valueAt(row []string, column map[string]int, name string) string {
	i, found := column[name]
	if !found || i >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[i])
}

// toInt turns text into a whole number; anything else gives 0.
func toInt(text string) int {
	// strconv.ParseFloat also accepts "2.0", which Excel may write.
	number, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return 0
	}
	return int(number)
}

// dateText turns an Excel date number (days since 1899-12-30) into
// "YYYY-MM-DD". Any other text is returned unchanged.
func dateText(text string) string {
	days, err := strconv.ParseFloat(text, 64)
	if err != nil || days < 1 {
		return text
	}
	start := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	return start.AddDate(0, 0, int(days)).Format("2006-01-02")
}

// mergeScan updates the master with a new folder scan:
// sasqc columns are refreshed, new runs are added, people columns stay.
func mergeScan(m *Master, results []LogResult, snap map[string]fileState) {
	// Find programs by name; remember which ones have a log now.
	byName := map[string]int{}
	for i, p := range m.Programs {
		byName[p.Name] = i
	}
	seen := map[string]bool{}

	// Update (or add) the row of every scanned log, and add its run.
	for _, r := range results {
		name := programName(r.Path)
		seen[name] = true
		i, found := byName[name]
		if !found {
			m.Programs = append(m.Programs, Program{Name: name, QCStatus: qcStatuses[0], Extra: map[string]string{}})
			i = len(m.Programs) - 1
			byName[name] = i
		}
		updateFromLog(&m.Programs[i], r)
		addRun(m, name, r, snap)
	}

	// Programs whose log is gone keep their row and notes.
	for i := range m.Programs {
		if !seen[m.Programs[i].Name] {
			m.Programs[i].Log = "log missing"
		}
	}
	countRuns(m)
	sortMaster(m)
}

// programName turns a log path into a program name: "sub\t_demog.log" -> "sub/t_demog".
func programName(logPath string) string {
	// filepath.ToSlash uses "/" on every system, so names match on Windows and Linux.
	name := filepath.ToSlash(logPath)
	return name[:len(name)-len(filepath.Ext(name))]
}

// updateFromLog copies the scan result of one log into its program row.
func updateFromLog(p *Program, r LogResult) {
	p.Log = logStatus(r)
	p.Errors, p.Warnings, p.Notes = r.Errors, r.Warnings, r.Notes
	p.RunTime = runTimeText(r)
}

// logStatus returns PASS, FAIL, not finished, or read error for one scanned log.
// A log without SAS's closing "The SAS System used" NOTE is still being
// written (or the run was stopped), so it is "not finished".
func logStatus(r LogResult) string {
	switch {
	case r.ReadError != "":
		return "read error"
	case !r.TotalFromSAS:
		return "not finished"
	case r.Passed:
		return "PASS"
	default:
		return "FAIL"
	}
}

// runTimeText returns the run time as text, or "" when it is unknown.
func runTimeText(r LogResult) string {
	if r.TotalSec <= 0 {
		return ""
	}
	return formatDuration(r.TotalSec)
}

// addRun records the run of this log in the history.
// SAS writes nothing while a long step runs, so one run can be seen several
// times while it is unfinished. Rule:
//   - the same time stamp as a recorded run: nothing to do;
//   - the newest run is "not finished" and the log did not get smaller:
//     it is the same run, so that row is updated;
//   - otherwise it is a new run (a smaller log means SAS started a new session).
func addRun(m *Master, name string, r LogResult, snap map[string]fileState) {
	state, found := snap[r.Path]
	if !found {
		return
	}
	// Truncate drops the part below one second, so it matches the stored text.
	when := state.ModTime.Truncate(time.Second).Format(timeLayout)
	if hasRun(m.Runs, name, when) {
		return
	}
	run := Run{
		When: when, Program: name, Log: logStatus(r),
		Errors: r.Errors, Warnings: r.Warnings, Notes: r.Notes, RunTime: runTimeText(r), Size: state.Size,
	}

	// Same unfinished run seen again: update its row.
	last := newestRun(m.Runs, name)
	if last >= 0 && m.Runs[last].Log == "not finished" && state.Size >= m.Runs[last].Size {
		m.Runs[last] = run
		return
	}
	m.Runs = append(m.Runs, run)
}

// newestRun returns the position of the program's newest run, or -1.
func newestRun(runs []Run, program string) int {
	newest := -1
	for i, run := range runs {
		if run.Program == program && (newest < 0 || run.When > runs[newest].When) {
			newest = i
		}
	}
	return newest
}

// hasRun returns true when the history already has this program at this time.
func hasRun(runs []Run, program, when string) bool {
	for _, run := range runs {
		if run.Program == program && run.When == when {
			return true
		}
	}
	return false
}

// combineRuns adds runs from "earlier" that the master does not have yet.
// Watch mode uses it to keep runs found while the file was open in Excel.
func combineRuns(m *Master, earlier []Run) {
	for _, run := range earlier {
		if !hasRun(m.Runs, run.Program, run.When) {
			m.Runs = append(m.Runs, run)
		}
	}
	countRuns(m)
	sortMaster(m)
}

// countRuns sets each program's run count and newest run time from the history.
func countRuns(m *Master) {
	for i := range m.Programs {
		p := &m.Programs[i]
		p.Runs, p.LastRun = 0, ""
		for _, run := range m.Runs {
			if run.Program == p.Name {
				p.Runs++
				// The time text sorts like the time itself, so ">" finds the newest.
				if run.When > p.LastRun {
					p.LastRun = run.When
				}
			}
		}
	}
}

// sortMaster puts programs in name order and runs in time order.
func sortMaster(m *Master) {
	// sort.Slice sorts a list with our own "comes before" rule.
	sort.Slice(m.Programs, func(a, b int) bool { return m.Programs[a].Name < m.Programs[b].Name })
	sort.SliceStable(m.Runs, func(a, b int) bool {
		if m.Runs[a].When != m.Runs[b].When {
			return m.Runs[a].When < m.Runs[b].When
		}
		return m.Runs[a].Program < m.Runs[b].Program
	})
}

// saveMaster writes the master file safely:
//   - not when Excel or LibreOffice has it open (lock file next to it),
//   - not over a file that exists but cannot be read,
//   - first to a temporary file, then renamed, so a crash never leaves half a file.
func saveMaster(path string, m Master) error {
	// Is the file open in Excel or LibreOffice?
	if lock := findLockFile(path); lock != "" {
		return fmt.Errorf("master file is open (lock file %s); close it in Excel. If nobody has it open, delete the lock file", lock)
	}

	// Never write over a file we cannot read.
	if _, err := os.Stat(path); err == nil {
		if _, err := readXLSX(path); err != nil {
			return fmt.Errorf("not writing %s, it cannot be read: %w", path, err)
		}
	}

	// Write a temporary file with a unique name (two people may run sasqc
	// at the same time), then put it in place.
	temp, err := uniqueTempName(path)
	if err != nil {
		return err
	}
	if err := writeXLSX(temp, masterSheets(m)); err != nil {
		// os.Remove deletes the unfinished temporary file.
		os.Remove(temp)
		return err
	}
	// os.Rename replaces the old file in one step. On Windows it fails while Excel has the file open.
	if err := os.Rename(temp, path); err != nil {
		os.Remove(temp)
		return fmt.Errorf("master file is open or locked, could not replace it: %w", err)
	}
	return nil
}

// uniqueTempName creates an empty temporary file next to path and returns its name.
func uniqueTempName(path string) (string, error) {
	// os.CreateTemp makes a new file whose name has a random part in place of "*".
	file, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return "", err
	}
	name := file.Name()
	return name, file.Close()
}

// findLockFile returns the lock file that Excel ("~$name") or LibreOffice
// (".~lock.name#") creates next to an open file, or "" if there is none.
func findLockFile(path string) string {
	dir, name := filepath.Split(path)
	candidates := []string{"~$" + name, ".~lock." + name + "#"}
	// Excel sometimes replaces the first two letters of the name with "~$".
	if len(name) > 2 {
		candidates = append(candidates, "~$"+name[2:])
	}
	for _, candidate := range candidates {
		if _, err := os.Stat(filepath.Join(dir, candidate)); err == nil {
			return candidate
		}
	}
	return ""
}

// masterSheets turns the master into the two Excel sheets.
func masterSheets(m Master) []Sheet {
	return []Sheet{programsSheetData(m), runsSheetData(m)}
}

// programsSheetData builds the "Programs" sheet with colors and the drop-down.
func programsSheetData(m Master) Sheet {
	header := append(append([]string{}, programHeader...), m.ExtraHeaders...)
	widths := []float64{28, 13, 9, 10, 8, 7, 20, 11, 14, 50, 10, 12}
	for range m.ExtraHeaders {
		widths = append(widths, 16)
	}

	// One row per program: sasqc columns, people columns, then extra columns.
	var rows [][]Cell
	for _, p := range m.Programs {
		row := []Cell{text(p.Name), text(p.Log), num(p.Errors), num(p.Warnings), num(p.Notes), num(p.Runs),
			text(p.LastRun), text(p.RunTime), text(p.QCStatus), text(p.QCNote), text(p.Who), text(p.Date)}
		for _, header := range m.ExtraHeaders {
			row = append(row, text(p.Extra[header]))
		}
		rows = append(rows, row)
	}

	return Sheet{
		Name: programsSheet, Header: header, Rows: rows, Widths: widths, AutoCols: programAutoCols,
		Dropdown: &Dropdown{Col: 8, Values: qcStatuses},
		Colors: []ColorRule{
			{Col: 1, Text: "PASS", Color: "green"}, {Col: 1, Text: "FAIL", Color: "red"},
			{Col: 1, Text: "read error", Color: "red"}, {Col: 1, Text: "log missing", Color: "grey"},
			{Col: 1, Text: "not finished", Color: "yellow"},
			{Col: 8, Text: "Final", Color: "green"}, {Col: 8, Text: "Differences", Color: "red"},
			{Col: 8, Text: "In QC", Color: "yellow"}, {Col: 8, Text: "Not started", Color: "grey"},
		},
	}
}

// runsSheetData builds the "Run history" sheet (all columns filled by sasqc).
func runsSheetData(m Master) Sheet {
	var rows [][]Cell
	for _, r := range m.Runs {
		rows = append(rows, []Cell{text(r.When), text(r.Program), text(r.Log),
			num(r.Errors), num(r.Warnings), num(r.Notes), text(r.RunTime), Cell{Num: float64(r.Size), IsNum: true}})
	}
	return Sheet{
		Name: runsSheet, Header: runHeader, Rows: rows, AutoCols: len(runHeader),
		Widths: []float64{20, 28, 13, 9, 10, 8, 11, 11},
		Colors: []ColorRule{{Col: 2, Text: "PASS", Color: "green"}, {Col: 2, Text: "FAIL", Color: "red"},
			{Col: 2, Text: "not finished", Color: "yellow"}},
	}
}

// text makes a text cell.
func text(s string) Cell { return Cell{Text: s} }

// num makes a number cell.
func num(n int) Cell { return Cell{Num: float64(n), IsNum: true} }

// logProblem is true when a program's log is not a clean PASS.
func logProblem(p Program) bool {
	return p.Log != "PASS"
}
