# sasqc

Checks SAS `.log` files for errors, warnings, and risky notes, and writes an HTML report.
Runs 100% offline. No internet, no install, one file.

## Install

Build it once (needs [Go](https://go.dev/dl/) 1.22+ on the build machine only):

```
go build -o sasqc .                              # Linux
GOOS=windows go build -o sasqc.exe .             # Windows (from Linux)
go build -o sasqc.exe .                          # Windows (on Windows)
```

Copy `sasqc` (or `sasqc.exe`) anywhere. Nothing else is needed.

## Run

```
sasqc mylog.log                  # summary of one log on screen
sasqc logs/                      # scan all .log files (also subfolders) -> logs/qc_report.html
sasqc diff old.log new.log       # compare two runs -> diff_report.html
sasqc master logs/               # update the master file logs/<study>_master.xlsx (+ .html)
sasqc watch logs/                # keep running; update the report and master file when a log changes
```

Add `--study ABC123` to `master` or `watch` to choose the study name. Default: the folder's name.

Note: `sasqc logs/` makes the same `qc_report.html` as before. The new features are the
`master` and `watch` commands. Run them to see the new files.

## Try it on the test logs

```
go build -o sasqc .                       # rebuild first, or you run the old program
./sasqc testlogs/01_clean.log             # one log, summary on screen
./sasqc testlogs                          # -> testlogs/qc_report.html
./sasqc master testlogs --study DEMO      # -> testlogs/DEMO_master.xlsx and DEMO_master.html
./sasqc watch testlogs --study DEMO       # leave running, then in a 2nd terminal:
                                          #   echo "ERROR: test" >> testlogs/01_clean.log
                                          # within ~20 s the report shows 01_clean as FAIL.
                                          # Ctrl+C to stop. Undo: git checkout testlogs/01_clean.log
```

Open `DEMO_master.xlsx` in Excel, type in the white columns (QC status, QC note, Who, Date),
save and close it, then run `master` again: your typing is kept.

In watch mode, leave the terminal open. Every 5 seconds sasqc checks the folder.
When a log is new, changed, or deleted (and SAS has finished writing it), the report is rebuilt.
An open report page reloads itself every 10 seconds. Press Ctrl+C to stop.

Open the `.html` file in any browser. It works offline.

Exit code: `0` = all good, `1` = wrong arguments or file error, `2` = a log failed or something got worse.

## Master file

One Excel file per study, `<study>_master.xlsx`, in the log folder, plus `<study>_master.html` to view it.

- **Programs** sheet: one row per log.
  - Grey columns are filled by sasqc: Log (PASS, FAIL, not finished, log missing), Errors, Warnings, Notes, Runs, Last run, Run time.
  - White columns are for people: QC status (drop-down: Not started, In QC, Differences, Final), QC note, Who, Date.
- **Run history** sheet: one row each time a log changes (a new run).
- What people type is kept on every update. Columns you add to Programs are kept too. Other sheets you add are **not** kept.
- If the file is open in Excel, sasqc does not write it. It says so, keeps the new runs, and saves when the file is closed.
- sasqc never writes over a master file it cannot read. It stops with an error instead.
- The file holds only counts and statuses, never log text.

## How it works

- Every line that starts with `ERROR`, `WARNING`, or a risky `NOTE` is flagged:
  - **HIGH**: ERROR
  - **MEDIUM**: WARNING, uninitialized variable, MERGE repeats of BY, invalid data
  - **LOW**: char/numeric conversion, missing values generated, 0 observations
- A log **FAILS** if it has any HIGH or MEDIUM issue.
- Step times (`real time`, `cpu time`) are read to show the 10 slowest steps.
- Known ERRORs get a plain-English cause and fix (from `errors.json`).
- `diff` shows new/removed ERRORs and WARNINGs, row counts per data set, and run time changes.

## Using the report

- Top line: how many logs passed.
- Click a column header to sort. Use the box and drop-down to filter.
- Click a row to see its issues, explanations, and slowest-steps chart.
- Red = worse / failed, yellow = check it, green = OK / better.

## Changing the checks

- **Add a rule:** edit the `rules` table at the top of `main.go`.
- **Add an ERROR explanation:** edit `errors.json` (`*` matches any text).
- Rebuild after any change, then run `go test ./...`.

## Bash version (no compiled program)

`bash/sasqc.sh` does the same checks as the Go program, as one plain-text script
that IT can read line by line. It needs only `bash`, `awk`, `find`, `sort`, `date`
(Linux, macOS, or Git Bash on Windows). No network, no `eval`, no temp files.

```
bash bash/sasqc.sh mylog.log     # summary of one log on screen
bash bash/sasqc.sh logs/         # -> logs/qc_report.html
bash bash/test_sasqc.sh          # run the tests
```

Done so far: one log + folder report. Coming next: `diff`, `master`, `watch`.
Rules and ERROR explanations are tables at the top of the script.
