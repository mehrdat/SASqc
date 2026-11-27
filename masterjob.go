package main

// This file runs one update of the master file and remembers what is
// needed to retry when the file is open in Excel.

import (
	// fmt prints messages.
	"fmt"
	// os reads the time stamp of the master file.
	"os"
	// time compares time stamps.
	"time"
)

// masterJob keeps the state of the master file between updates.
type masterJob struct {
	study     string
	xlsxPath  string
	htmlPath  string
	refresh   int       // page reload seconds (0 = no reload)
	memory    Master    // the last merged master, incl. runs not saved yet
	pending   bool      // true while the last save failed: retry next time
	errShown  bool      // the "will retry" message was already printed
	savedTime time.Time // time stamp of the master file after our last save
}

// newMasterJob prepares the master file paths for a folder.
func newMasterJob(folder, study string, refresh int) *masterJob {
	name := studyName(folder, study)
	xlsxPath, htmlPath := masterPaths(folder, name)
	return &masterJob{study: name, xlsxPath: xlsxPath, htmlPath: htmlPath, refresh: refresh}
}

// needsUpdate is true when the last save failed, or people saved the file
// since our last save (so the page must show their changes).
func (job *masterJob) needsUpdate() bool {
	return job.pending || !fileTime(job.xlsxPath).Equal(job.savedTime)
}

// update reads the master file, adds the new scan, and writes the file and page.
// The page is written even when the Excel file cannot be saved.
func (job *masterJob) update(results []LogResult, snap map[string]fileState) error {
	// Read what is in the file now (people may have typed in it).
	m, err := loadMaster(job.xlsxPath)
	if err != nil {
		job.pending = true
		return err
	}

	// Keep runs found earlier that could not be saved yet, then add the new scan.
	combineRuns(&m, job.memory.Runs)
	mergeScan(&m, results, snap)
	m.Study = job.study
	job.memory = m

	// Write the page first: it works even while Excel has the file open.
	htmlErr := writeMasterHTML(job.htmlPath, m, job.refresh)
	if err := saveMaster(job.xlsxPath, m); err != nil {
		job.pending = true
		return err
	}
	job.pending = false
	job.savedTime = fileTime(job.xlsxPath)
	return htmlErr
}

// updateAndTell runs update and prints the result. A save problem is
// printed once, not every few seconds, until a save works again.
func (job *masterJob) updateAndTell(results []LogResult, snap map[string]fileState) {
	err := job.update(results, snap)
	if err != nil {
		if !job.errShown {
			fmt.Printf("%s %v\n         Will retry every %d seconds.\n", clock(), err, int(watchInterval.Seconds()))
			job.errShown = true
		}
		return
	}
	if job.errShown {
		fmt.Println(clock(), "Master file saved again.")
		job.errShown = false
	}
	fmt.Printf("%s master file updated (%s)\n", clock(), finalText(job.memory))
}

// finalText returns e.g. "3 of 50 final".
func finalText(m Master) string {
	final := 0
	for _, p := range m.Programs {
		if p.QCStatus == "Final" {
			final++
		}
	}
	return fmt.Sprintf("%d of %d final", final, len(m.Programs))
}

// fileTime returns a file's time stamp, or the zero time if it has none.
func fileTime(path string) time.Time {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

// runMaster updates the master file once (the "sasqc master" command).
func runMaster(folder, study string) (bool, error) {
	// Look at the logs and scan them.
	snap, err := snapshotLogs(folder)
	if err != nil {
		return false, err
	}
	results, err := scanFolder(folder)
	if err != nil {
		return false, err
	}

	// Update the file and the page.
	job := newMasterJob(folder, study, 0)
	if err := job.update(results, snap); err != nil {
		return false, err
	}

	// Tell the user what was written, and which added sheets were not kept.
	if len(job.memory.DroppedSheets) > 0 {
		fmt.Println("Warning: these sheets are not kept:", job.memory.DroppedSheets)
	}
	fmt.Printf("Master file written: %s (%s)\nMaster page written: %s\n", job.xlsxPath, finalText(job.memory), job.htmlPath)
	return true, nil
}
