# Watch mode — short design

## Intent
The user wants the QC report to update by itself every time a SAS program finishes,
without re-running sasqc by hand. First step toward a "master file" that tracks
every program, run, and QC conversation (separate project, designed later).

## Goals
- `sasqc watch <folder>` keeps running and rebuilds `qc_report.html` when a `.log` is added, changed, or removed.
- Never report on a half-written log: wait until the log's size stops changing.
- An open browser tab shows the latest report without the user clicking reload.
- One printed line per update, e.g. `10:42:05 02_error.log changed, report updated (2 of 6 passed)`.
- Ctrl+C stops it.

## Non-goals
- No history between runs (that is the master file project).
- No server, no network, no copying logs anywhere.

## Constraints
- Go standard library only; no `net`/`net/http` (CLAUDE.md).
- Works on Windows, Linux, and network/shared drives.
- Reads only the folder the user names, with the user's own permissions.

## Approaches
- **A. Poll the folder every 5 seconds (picked).** Compare each `.log`'s size and time stamp with the last check. Standard library only; works on network drives.
- B. OS file-change notifications. Needs external packages or raw syscalls; unreliable on network drives.
- C. Call sasqc from the end of each SAS program (`x` command). Often blocked (XCMD disabled); needs changes in every program.

User approved A.

## Design
- `main` routes `sasqc watch <folder>` to `runWatch(folder)`.
- `snapshotLogs(folder)` returns a map: log path -> {size, mod time}. Reuses `findLogFiles`.
- Each 5-second tick: take a new snapshot. If it differs from the last one, remember it and wait one more tick. When two snapshots in a row are equal and differ from the last one reported, rebuild the report (logs have stopped growing).
- The rebuild reuses `scanFolder` + `writeReport`. Watch mode passes an auto-refresh value so the page gets `<meta http-equiv="refresh" content="10">`. The normal folder report has no refresh.
- The report file itself is not a `.log`, so writing it never triggers a rebuild.
- A first report is written right away when watch starts.

## Left to the builder
- Exact names of helpers and how the auto-refresh flag reaches the template.
- Wording of the printed lines.
