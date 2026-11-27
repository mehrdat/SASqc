package main

// This file writes the master page: a simple offline HTML view of the master file.

import (
	// html/template fills the page and escapes text, so notes can never break it.
	"html/template"
	// os creates the page file.
	"os"
	// strings has helpers like ReplaceAll and ToLower.
	"strings"
	// time gives the current time for the page header.
	"time"
)

// masterPage is everything the master page template needs.
type masterPage struct {
	Study       string
	Generated   string
	Refresh     int // seconds between automatic reloads; 0 = never
	Total       int
	Final       int
	Differences int
	LogProblems int
	Statuses    []string
	Dropped     []string // sheets people added that sasqc does not keep
	Rows        []masterRow
}

// masterRow is one program and its runs, newest first.
type masterRow struct {
	Program
	History []Run
}

// writeMasterHTML writes the master page. refreshSeconds > 0 makes it reload itself.
func writeMasterHTML(path string, m Master, refreshSeconds int) error {
	// Build the page from the template; cssName is usable inside it.
	page := template.Must(template.New("master").Funcs(template.FuncMap{"cssName": cssName}).Parse(masterTemplate))

	// Fill in the page data.
	data := masterPage{
		Study: m.Study, Generated: time.Now().Format("2006-01-02 15:04"), Refresh: refreshSeconds,
		Total: len(m.Programs), Statuses: qcStatuses, Dropped: m.DroppedSheets,
	}
	for _, p := range m.Programs {
		countStatus(&data, p)
		data.Rows = append(data.Rows, masterRow{Program: p, History: runsOf(m.Runs, p.Name)})
	}

	// Write the file.
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return page.Execute(file, data)
}

// countStatus adds one program to the counts in the page header.
func countStatus(data *masterPage, p Program) {
	if p.QCStatus == "Final" {
		data.Final++
	}
	if p.QCStatus == "Differences" {
		data.Differences++
	}
	if logProblem(p) {
		data.LogProblems++
	}
}

// runsOf returns the runs of one program, newest first.
func runsOf(runs []Run, program string) []Run {
	var list []Run
	for i := len(runs) - 1; i >= 0; i-- {
		if runs[i].Program == program {
			list = append(list, runs[i])
		}
	}
	return list
}

// cssName turns a status like "Not started" into a CSS class like "not-started".
func cssName(status string) string {
	return strings.ReplaceAll(strings.ToLower(status), " ", "-")
}

// masterTemplate is the whole page: inline CSS and JS, works offline.
// Each program is one <tbody>: a summary row plus a hidden run-history row.
const masterTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
{{if .Refresh}}<meta http-equiv="refresh" content="{{.Refresh}}">{{end}}
<title>{{.Study}} master</title>
<style>
  body { font-family: Arial, sans-serif; margin: 24px; color: #222; }
  h1 { margin: 0 0 4px; }
  .meta { color: #666; margin-bottom: 14px; }
  .summary { font-size: 18px; padding: 10px 14px; background: #eef3f8; border-radius: 6px; margin-bottom: 14px; }
  .warn { background: #fff4d6; padding: 8px 12px; border-radius: 6px; margin-bottom: 14px; }
  .controls { margin-bottom: 12px; }
  .controls input, .controls select { padding: 6px; font-size: 14px; }
  table { border-collapse: collapse; width: 100%; }
  th, td { padding: 7px 10px; border-bottom: 1px solid #ddd; text-align: left; vertical-align: top; }
  th { background: #1f4e78; color: #fff; position: sticky; top: 0; }
  tr.main { cursor: pointer; }
  tr.main:hover { background: #f5f8fb; }
  .num { text-align: right; }
  .tag { padding: 2px 8px; border-radius: 10px; font-size: 13px; white-space: nowrap; }
  .pass, .final { background: #c6efce; color: #006100; }
  .fail, .read-error, .differences { background: #ffc7ce; color: #9c0006; }
  .in-qc, .not-finished { background: #ffeb9c; color: #9c5700; }
  .log-missing, .not-started { background: #ededed; color: #595959; }
  tr.detail { display: none; background: #fafafa; }
  tr.detail.open { display: table-row; }
  tr.detail table { width: auto; margin: 4px 0 8px; }
  tr.detail th { background: #e7e7e7; color: #222; position: static; }
</style>
</head>
<body>
<h1>{{.Study}} — master</h1>
<div class="meta">Updated {{.Generated}}. Type QC status and notes in the Excel master file; this page shows them.</div>
<div class="summary">{{.Final}} of {{.Total}} final · {{.Differences}} differences · {{.LogProblems}} log problems</div>
{{if .Dropped}}<div class="warn">These sheets in the Excel file are not kept by sasqc: {{range $i, $s := .Dropped}}{{if $i}}, {{end}}{{$s}}{{end}}</div>{{end}}

<div class="controls">
  <input id="search" type="text" placeholder="Search program or note..." oninput="filterRows()">
  <select id="status" onchange="filterRows()">
    <option value="">All QC statuses</option>
    {{range .Statuses}}<option value="{{.}}">{{.}}</option>{{end}}
  </select>
</div>

<table>
  <thead><tr>
    <th>Program</th><th>Log</th><th class="num">Errors</th><th class="num">Warnings</th><th class="num">Notes</th>
    <th class="num">Runs</th><th>Last run</th><th>Run time</th><th>QC status</th><th>QC note</th><th>Who</th><th>Date</th>
  </tr></thead>
  {{range .Rows}}
  <tbody class="program" data-status="{{.QCStatus}}" data-text="{{.Name}} {{.QCNote}} {{.Who}}">
    <tr class="main" onclick="toggle(this)">
      <td>{{.Name}}</td>
      <td><span class="tag {{cssName .Log}}">{{.Log}}</span></td>
      <td class="num">{{.Errors}}</td><td class="num">{{.Warnings}}</td><td class="num">{{.Notes}}</td>
      <td class="num">{{.Runs}}</td><td>{{.LastRun}}</td><td>{{.RunTime}}</td>
      <td>{{if .QCStatus}}<span class="tag {{cssName .QCStatus}}">{{.QCStatus}}</span>{{end}}</td>
      <td>{{.QCNote}}</td><td>{{.Who}}</td><td>{{.Date}}</td>
    </tr>
    <tr class="detail"><td colspan="12">
      {{if .History}}
      <table>
        <tr><th>Run</th><th>Log</th><th class="num">Errors</th><th class="num">Warnings</th><th class="num">Notes</th><th>Run time</th></tr>
        {{range .History}}
        <tr><td>{{.When}}</td><td><span class="tag {{cssName .Log}}">{{.Log}}</span></td>
          <td class="num">{{.Errors}}</td><td class="num">{{.Warnings}}</td><td class="num">{{.Notes}}</td><td>{{.RunTime}}</td></tr>
        {{end}}
      </table>
      {{else}}No runs recorded.{{end}}
    </td></tr>
  </tbody>
  {{end}}
</table>

<script>
  // Show or hide the run history under a program row.
  function toggle(row) {
    row.nextElementSibling.classList.toggle('open');
  }

  // Hide programs that do not match the search box and the status choice.
  function filterRows() {
    var text = document.getElementById('search').value.toLowerCase();
    var status = document.getElementById('status').value;
    document.querySelectorAll('tbody.program').forEach(function (body) {
      var textOk = body.dataset.text.toLowerCase().indexOf(text) >= 0;
      var statusOk = status === '' || body.dataset.status === status;
      body.style.display = textOk && statusOk ? '' : 'none';
    });
  }
</script>
</body>
</html>
`
