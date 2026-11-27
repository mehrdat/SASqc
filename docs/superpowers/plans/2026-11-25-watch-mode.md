# Watch Mode Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `sasqc watch <folder>` keeps running and rebuilds `qc_report.html` whenever a `.log` in the folder is added, changed, or removed, once it has stopped growing.

**Architecture:** Poll every 5 seconds. A snapshot maps each log path to its size and mod time. A small `watcher` decides when to rebuild: a snapshot must differ from the last reported one AND be equal to the previous check (logs stable). The rebuild reuses `scanFolder` and the existing report, with an optional `<meta http-equiv="refresh">`.

**Tech Stack:** Go 1.22, standard library only.

**Spec:** `docs/superpowers/specs/2026-11-25-watch-mode-design.md`

## Global Constraints

- Standard library only; never import `net`, `net/http`, or any network package.
- Paths via `filepath`; works on Windows and Linux.
- Comment above every block; explain each Go function/package the first time it appears in a file.
- Short functions, plain names.
- Poll interval: 5 seconds. Page auto-refresh: 10 seconds, watch mode only.
- After all tasks: `go test ./...` and `go vet ./...`, then stop and wait for the user.

## Review Focus

- A log is deleted while watching: the report must be rebuilt without it (test in Task 1: `TestWatcherRebuildsOnDelete`).
- A log is still being written: no rebuild until two checks in a row see the same size (test in Task 1: `TestWatcherWaitsUntilStable`).
- The folder becomes unreadable (network drive drops): print the error, keep watching, do not exit (handled in `runWatch`, Task 2; manual check).
- Writing `qc_report.html` must not trigger another rebuild: snapshots contain only `.log` files (test in Task 1: `TestSnapshotOnlyLogs`).
- Nothing changes: no rebuild and no printed line (test in Task 1: `TestWatcherNoChange`).

---

### Task 1: Snapshot and change detection

**Files:**
- Create: `watch.go`
- Test: `watch_test.go`

**Interfaces:**
- Produces:
  - `type fileState struct { Size int64; ModTime time.Time }`
  - `func snapshotLogs(folder string) (map[string]fileState, error)` — keys are paths relative to `folder`; uses `findLogFiles`.
  - `func sameSnapshot(a, b map[string]fileState) bool`
  - `func changedNames(old, new map[string]fileState) []string` — sorted relative paths that were added, changed, or removed.
  - `type watcher struct { reported, previous map[string]fileState }`
  - `func (w *watcher) check(current map[string]fileState) bool` — true means "rebuild now".

`check` rule:
```
if same(current, reported): previous = current; return false
if same(current, previous): reported = current; return true
previous = current; return false
```

- [ ] **Step 1: Write failing tests** in `watch_test.go`:
  - `TestSnapshotOnlyLogs`: temp dir with `a.log`, `qc_report.html`, `sub/b.LOG` → keys exactly `a.log`, `sub/b.LOG` (use `filepath.Join`).
  - `TestWatcherNoChange`: `w := watcher{reported: s, previous: s}`; `w.check(s)` false.
  - `TestWatcherWaitsUntilStable`: start reported=previous=s1; `check(s2)` false; `check(s3)` false (still growing); `check(s3)` true; `check(s3)` false.
  - `TestWatcherRebuildsOnDelete`: reported=previous={a,b}; `check({a})` false; `check({a})` true.
  - `TestChangedNames`: old {a:1, b:1, c:1}, new {a:1, b:2, d:1} → `[b c d]`.
- [ ] **Step 2: Run** `go test -run 'Snapshot|Watcher|ChangedNames' ./...` — expect FAIL (undefined).
- [ ] **Step 3: Implement** the Interfaces above in `watch.go`.
- [ ] **Step 4: Run** same command — expect PASS.

### Task 2: `sasqc watch` command and auto-refresh

**Files:**
- Modify: `report.go` (add refresh), `main.go` (route + usage), `watch.go` (`runWatch`)
- Test: `watch_test.go`

**Interfaces:**
- Consumes: Task 1.
- Produces:
  - `func writeReportRefresh(fileName, folder string, results []LogResult, refreshSeconds int) error`; `writeReport` calls it with `0`. `reportData` gets `Refresh int`; template adds `{{if .Refresh}}<meta http-equiv="refresh" content="{{.Refresh}}">{{end}}` in `<head>`.
  - `func runWatch(folder string) error` — writes the first report at once, then loops forever: sleep 5 s, snapshot, `check`, and on true scan + write report (refresh 10) and print `15:04:05 <names> changed, report updated (P of T passed)`. A snapshot/scan/write error is printed with the time and the loop continues.
  - `main`: `sasqc watch <folder>` (len(os.Args)==3, Args[1]=="watch") calls `runWatch`; usage text gets the line `sasqc watch <folder>            keep running, update the report when a log changes (Ctrl+C stops)`.

- [ ] **Step 1: Write failing test** `TestReportRefresh`: write report with refresh 10 → file contains `http-equiv="refresh" content="10"`; with `writeReport` → does not contain `http-equiv="refresh"`.
- [ ] **Step 2: Run** `go test -run ReportRefresh ./...` — expect FAIL.
- [ ] **Step 3: Implement** `writeReportRefresh`, `runWatch`, the `main` route, and usage text. Add `sasqc watch logs/` to README "Run" section.
- [ ] **Step 4: Run** `go test ./... && go vet ./...` — expect PASS.
- [ ] **Step 5: Manual check:** `go build -o sasqc . && ./sasqc watch <tempcopy of testlogs>`; append a line to a log; within ~10 s a line is printed and the report updates. Ctrl+C stops it.
