# Master file — design

## Intent
A study has 50+ SAS programs, each run many times and QC'd by a colleague through
"ping-pong" rounds until the compare shows no differences. Today the status is spread
over many feedback/tracker files nobody can find. The user wants ONE master file per
study that shows, for every program, its log health, run history, and QC status, so
"final" programs can be reported to data management with confidence.

## Goals
- One `<study>_master.xlsx` in the log folder; never a new file per day.
- sasqc fills the machine columns from the logs; people type QC status/note/who/date in Excel.
- Every run (log time stamp change) is added to a "Run history" sheet inside the same file.
- A simple `<study>_master.html` beside it shows everything (offline, inline CSS/JS).
- Professional Excel: styled header, frozen header row, filters, column widths,
  status drop-down, colors that follow the status.
- Works with `sasqc watch` and as a one-shot command.

## Non-goals
- No archive of QC conversations (only the current note).
- No automatic compare detection (adding code to SAS programs is not allowed — too slow).
- No pairing of main/QC logs on one row (later, if a naming rule exists).
- No server, no network.

## Anti-goals
- Losing text people typed. Any rewrite must keep the human columns.
- A corrupt master file. Write to a temp file and rename.

## Constraints
- Go standard library only (`archive/zip`, `encoding/xml`); no network packages.
- Windows + Linux; shared drive. Excel locks an open file on Windows.
- Code style rules from CLAUDE.md (short functions, comment every block, explain first use).

## Approaches (user picked A)
- **A. Excel file people edit + HTML page (picked).** Standard library, familiar tool.
- B. Edit directly in the HTML page via the browser's file access API. Chromium only, may be blocked by IT.
- C. Local web server. Violates the no-`net/http` rule.

## Decided with the user
- File name: `<study>_master.xlsx` and `<study>_master.html`, in the log folder.
- Study name: the folder's name, or `--study NAME`.
- Sheet "Programs", one row per log (program = log path relative to the folder, without `.log`, `/` as separator):
  `Program | Log | Errors | Warnings | Notes | Runs | Last run | Run time | QC status | QC note | Who | Date`
  - sasqc columns (grey): Program … Run time. People columns (white): QC status … Date.
  - QC status drop-down: `Not started`, `In QC`, `Differences`, `Final`.
  - `Log` values: `PASS`, `FAIL`, `log missing`, `read error`.
- Sheet "Run history", one row per run:
  `Date/time | Program | Log | Errors | Warnings | Notes | Run time`
  - A run = a log whose modification time is not yet in the history for that program.
  - If sasqc was off, it catches up at the next start (only the latest run per log can be seen).
- A program whose log disappears keeps its row as `log missing`; its notes stay.
- HTML: header with counts (`31 of 50 final · 6 differences · 4 log problems`), search box,
  status filter, table; click a row to see that program's run history.

## Builder's calls
- Commands: `sasqc master <folder> [--study NAME]` (one update) and `sasqc watch <folder> [--study NAME]`
  (watch also keeps writing `qc_report.html`).
- Each update: read the existing xlsx (if any) → merge with the scan → write xlsx (temp + rename) → write html.
- If the xlsx can't be written (open in Excel), print `master file is open, will retry` and still write the html; watch retries every tick until it succeeds.
- Watch also notices when people save the xlsx (its time stamp changes) and rebuilds the html.
- Text cells are written as inline strings; dates/times sasqc writes are text (`2026-11-25 10:42`).
  When reading, a numeric cell in the `Date` column (Excel date serial) becomes `YYYY-MM-DD`.
- Sheets are found by name through `xl/workbook.xml` + its rels, columns by header text, so files re-saved by Excel still read.
- Colors via conditional formatting, so they update when people change the status in Excel.

## Safety rules (from review)
- Master file missing → start fresh. Master file exists but can't be opened or parsed → print an error and write NOTHING (never wipe notes).
- Excel lock files (`~$<name>.xlsx`, `.~lock.<name>#`) next to the master → treat as open; name the lock file in the message.
- Watch keeps a pending flag: new runs stay in memory until a write succeeds; "master file is open, will retry" is printed once per lock episode.
- Run history time is stored as `2006-01-02 15:04:05`; log modtime is truncated to seconds before comparing.
- Extra columns people add to "Programs" are carried through as text; other extra sheets are dropped with a warning naming them.
- The xlsx holds counts and statuses only, never log text (privacy).
- The reader is tested against a hand-built "Excel re-save" zip (shared strings incl. rich text, `t="s"`, date serial, absolute rels Target, Programs not first, empty cells omitted).
