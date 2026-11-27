# Master File Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans. Steps use checkbox (`- [ ]`) syntax.

**Goal:** One `<study>_master.xlsx` + `<study>_master.html` per log folder: log health, run history, and people's QC status.
**Architecture:** Small generic xlsx writer/reader (archive/zip + encoding/xml). `master.go` loads the file, merges a folder scan, saves (temp + rename, never over an unreadable file). Watch mode keeps the master in memory with a pending flag.
**Tech Stack:** Go 1.22 standard library.
**Spec:** `docs/superpowers/specs/2026-11-25-master-file-design.md`

## Global Constraints
- Standard library only; no network packages. `filepath` for paths. CLAUDE.md comment rules.
- Never write over a master file that exists but could not be read.
- xlsx holds counts/statuses only, no log text.
- End: `go test ./...` and `go vet ./...`, then stop.

## Review Focus
- Garbage/locked file at the master path → left byte-identical (`TestSaveRefusesUnreadable`).
- Unchanged log merged twice → one history row (`TestMergeNoDuplicateRun`).
- Excel re-saved file (shared strings, rich text, date serial, absolute Target, Programs second) reads correctly (`TestReadExcelStyleFile`).
- Lock file `~$X_master.xlsx` present → save refuses with a message naming it (`TestSaveSeesLockFile`).
- Log deleted → row kept as `log missing`, notes kept (`TestMergeMissingLog`).

---

### Task 1: xlsx writer and reader
Files: `xlsx.go`, `xlsxread.go`, `xlsx_test.go`
- `type Cell struct { Text string; Num float64; IsNum bool }`
- `type Sheet struct { Name string; Header []string; Rows [][]Cell; Widths []float64; AutoCols int; Dropdown *Dropdown; Colors []ColorRule }`
- `type Dropdown struct { Col int; Values []string }`; `type ColorRule struct { Col int; Text string; Color string }` (Color: "green", "red", "yellow", "grey")
- `func writeXLSX(path string, sheets []Sheet) error`
- `func readXLSX(path string) (map[string][][]string, error)` — sheet name → rows (header row first), every cell as text, missing cells "".
- Tests: `TestXLSXRoundTrip`, `TestReadExcelStyleFile`, `TestReadXLSXGarbage` (error).

### Task 2: master data and merge
Files: `master.go`, `master_test.go`
- `type Program struct { Name, Log string; Errors, Warnings, Notes, Runs int; LastRun, RunTime, QCStatus, QCNote, Who, Date string; Extra map[string]string }`
- `type Run struct { When, Program, Log string; Errors, Warnings, Notes int; RunTime string }`
- `type Master struct { Study string; Programs []Program; Runs []Run; ExtraHeaders []string; DroppedSheets []string }`
- `func masterPaths(folder, study string) (xlsxPath, htmlPath string)`; `func studyName(folder, flag string) string`
- `func loadMaster(path string) (Master, error)` — missing file → empty Master, nil; unreadable → error.
- `func mergeScan(m *Master, results []LogResult, snap map[string]fileState)`
- `func combineRuns(m *Master, earlier []Run)` — union by (Program, When).
- `func saveMaster(path string, m Master) error` — lock-file check, temp + rename.
- Tests: `TestMergeAddsRun`, `TestMergeNoDuplicateRun`, `TestMergeMissingLog`, `TestMasterKeepsPeopleColumns`, `TestSaveRefusesUnreadable`, `TestSaveSeesLockFile`, `TestDateSerial`.

### Task 3: HTML board + commands
Files: `masterhtml.go`, `watch.go`, `main.go`, `README.md`, tests in `master_test.go`
- `func writeMasterHTML(path string, m Master) error` — counts header, search, status filter, click row → run history.
- `func updateMaster(job *masterJob, results []LogResult, snap map[string]fileState) ` — load, combine, merge, save, html; keeps pending.
- `sasqc master <folder> [--study NAME]`; `sasqc watch <folder> [--study NAME]` also updates the master.
- Tests: `TestMasterHTML`, `TestParseStudyFlag`.
- Manual: run `./sasqc master` on a scratch copy of testlogs; unzip -t the xlsx.
