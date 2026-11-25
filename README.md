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
```

Open the `.html` file in any browser. It works offline.

Exit code: `0` = all good, `1` = wrong arguments or file error, `2` = a log failed or something got worse.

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
