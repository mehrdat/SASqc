package main

import (
	// fmt prints text to the screen.
	"fmt"
	// os reads file information (size, time stamp).
	"os"
	// path/filepath builds file paths that work on both Windows and Linux.
	"path/filepath"
	// sort puts lists in order.
	"sort"
	// strings.Join puts a list of names into one line of text.
	"strings"
	// time waits between checks and prints the clock time.
	"time"
)

// Watch mode settings.
const (
	watchInterval      = 5 * time.Second // how often the folder is checked
	watchRefreshSecond = 10              // how often the open report page reloads itself
)

// fileState is what we remember about one log file between checks.
// If the size or the time stamp changes, the file has changed.
type fileState struct {
	Size    int64
	ModTime time.Time
}

// watcher decides when the report must be rebuilt.
//
//	reported: the logs as they were when the report was last written
//	previous: the logs as they were at the last check
type watcher struct {
	reported map[string]fileState
	previous map[string]fileState
}

// runWatch writes the report and the master file now, then checks the folder
// every few seconds and updates both when a log is added, changed, or removed.
// It runs until the user presses Ctrl+C.
func runWatch(folder, study string) error {
	// Take the first look at the folder.
	first, err := snapshotLogs(folder)
	if err != nil {
		return err
	}
	job := newMasterJob(folder, study, watchRefreshSecond)
	fmt.Printf("Watching %s every %d seconds. Press Ctrl+C to stop.\n", folder, int(watchInterval.Seconds()))
	fmt.Println("Master file:", job.xlsxPath)

	// Write the first report and master file.
	results, err := scanFolder(folder)
	if err != nil {
		return err
	}
	writeWatchReport(folder, results, "first report written")
	job.updateAndTell(results, first)

	// Check the folder again and again.
	w := watcher{reported: first, previous: first}
	for {
		// time.Sleep pauses the program for the given time.
		time.Sleep(watchInterval)
		checkOnce(folder, &w, job)
	}
}

// checkOnce takes one new look at the folder and updates what is needed.
// Errors (for example a network drive that is gone) are printed, not fatal.
func checkOnce(folder string, w *watcher, job *masterJob) {
	// Look at the folder; on error, print it and try again next time.
	current, err := snapshotLogs(folder)
	if err != nil {
		fmt.Println(clock(), "Error:", err)
		return
	}

	// Did logs change (and stop growing)? Remember the old state for the names.
	before := w.reported
	logsChanged := w.check(current)

	// Without a log change, only retry a failed save or show what people saved,
	// and only while no log is being written.
	if !logsChanged && (!sameSnapshot(current, w.reported) || !job.needsUpdate()) {
		return
	}

	// Scan the logs once, then update the report and the master file.
	results, err := scanFolder(folder)
	if err != nil {
		fmt.Println(clock(), "Error:", err)
		return
	}
	if logsChanged {
		names := strings.Join(changedNames(before, current), ", ")
		writeWatchReport(folder, results, names+" changed, report updated")
	}
	job.updateAndTell(results, current)
}

// writeWatchReport writes the self-refreshing report and prints one line
// about it. "what" says what happened.
func writeWatchReport(folder string, results []LogResult, what string) {
	reportPath := filepath.Join(folder, reportFileName)
	err := writeReportRefresh(reportPath, folder, results, watchRefreshSecond)
	if err != nil {
		fmt.Println(clock(), "Error:", err)
		return
	}
	fmt.Printf("%s %s (%d of %d passed)\n", clock(), what, countPassed(results), len(results))
}

// clock returns the current time as text, e.g. "10:42:05".
func clock() string {
	return time.Now().Format("15:04:05")
}

// snapshotLogs returns the size and time stamp of every .log file in the
// folder and its subfolders. Keys are paths relative to the folder.
func snapshotLogs(folder string) (map[string]fileState, error) {
	// Find all log files (same rule as the normal folder scan).
	files, err := findLogFiles(folder)
	if err != nil {
		return nil, err
	}

	// Remember size and time stamp of each file.
	snap := map[string]fileState{}
	for _, file := range files {
		info, err := os.Stat(file)
		if err != nil {
			continue // the file was deleted between listing and reading
		}
		shortPath, err := filepath.Rel(folder, file)
		if err != nil {
			shortPath = file
		}
		snap[shortPath] = fileState{Size: info.Size(), ModTime: info.ModTime()}
	}
	return snap, nil
}

// check is called with each new snapshot. It returns true when the report
// must be rebuilt: the logs differ from the last report AND did not change
// since the previous check (so SAS has finished writing them).
func (w *watcher) check(current map[string]fileState) bool {
	// Same as the last report: nothing to do.
	if sameSnapshot(current, w.reported) {
		w.previous = current
		return false
	}

	// Different from the report, but the same as last check: logs are stable.
	if sameSnapshot(current, w.previous) {
		w.reported = current
		return true
	}

	// Still changing: wait for the next check.
	w.previous = current
	return false
}

// sameSnapshot returns true when both snapshots have the same files
// with the same sizes and time stamps.
func sameSnapshot(a, b map[string]fileState) bool {
	return len(changedNames(a, b)) == 0
}

// changedNames returns the sorted names of logs that were added, changed,
// or removed between two snapshots.
func changedNames(old, new map[string]fileState) []string {
	var names []string

	// Added or changed: in "new" but missing or different in "old".
	for name, state := range new {
		oldState, found := old[name]
		// time.Equal compares two times (safer than ==).
		if !found || oldState.Size != state.Size || !oldState.ModTime.Equal(state.ModTime) {
			names = append(names, name)
		}
	}

	// Removed: in "old" but not in "new".
	for name := range old {
		if _, found := new[name]; !found {
			names = append(names, name)
		}
	}

	sort.Strings(names)
	return names
}
