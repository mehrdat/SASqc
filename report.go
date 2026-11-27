package main

import (
	// fmt formats numbers as text.
	"fmt"
	// html/template fills an HTML page with data. It escapes special
	// characters (like < and &), so log text can never break the page.
	"html/template"
	// os creates the report file.
	"os"
	// time gives the current date and time for the report header.
	"time"
)

// reportData is everything the HTML template needs.
type reportData struct {
	Folder    string
	Generated string
	Refresh   int // seconds between automatic page reloads; 0 = never
	Total     int
	Passed    int
	Failed    int
	Results   []reportRow
}

// reportRow is one log file plus its run-time chart.
type reportRow struct {
	LogResult        // all fields of LogResult (Path, Errors, ...) are available
	TotalText string // total run time as text, e.g. "6:15.04"
	Chart     Chart  // bar chart of the slowest steps
}

// Chart is a horizontal bar chart, ready to draw as SVG.
type Chart struct {
	Width  int
	Height int
	Bars   []Bar
}

// Bar is one step in the chart: a real time bar with a cpu time bar below it.
type Bar struct {
	X         int    // left edge of both bars, in pixels
	Y         int    // top of the real time bar
	Height    int    // thickness of the real time bar
	Width     int    // length of the real time bar
	CPUY      int    // top of the cpu time bar
	CPUHeight int    // thickness of the cpu time bar
	CPUWidth  int    // length of the cpu time bar
	TextY     int    // baseline of the text in this row
	ValueX    int    // where the time text starts (just after the longer bar)
	Label     string // step name and line, e.g. "PROC SORT  line 43 (program line 11)"
	Value     string // times as text, e.g. "48.61 s real / 1:12.90 cpu"
	Tooltip   string // shown when the mouse is over the row
}

// Chart layout in pixels.
const (
	chartTopN      = 10  // how many steps to show
	chartLabelArea = 290 // space on the left for step names
	chartBarArea   = 360 // longest bar
	chartValueArea = 190 // space on the right for the time text
	chartRowHeight = 26  // height of one row (two bars + gap)
	chartRealBar   = 10  // thickness of the real time bar
	chartCPUBar    = 7   // thickness of the cpu time bar
)

// writeReport writes the HTML report for all scanned log files.
// The page does not reload itself.
func writeReport(fileName string, folder string, results []LogResult) error {
	return writeReportRefresh(fileName, folder, results, 0)
}

// writeReportRefresh writes the HTML report. If refreshSeconds is more
// than 0, the open page reloads itself that often (used by watch mode).
func writeReportRefresh(fileName string, folder string, results []LogResult, refreshSeconds int) error {
	// template.Must stops the program if the template has a mistake.
	// template.New(...).Parse(...) reads the HTML template text below.
	// Funcs makes our Go function lineLabel usable inside the template.
	page := template.Must(template.New("report").Funcs(template.FuncMap{"lineLabel": lineLabel}).Parse(reportTemplate))

	// Collect the data shown on the page.
	passed := countPassed(results)
	data := reportData{
		Folder:  folder,
		Refresh: refreshSeconds,
		// time.Now().Format prints the date in the given layout.
		Generated: time.Now().Format("2006-01-02 15:04"),
		Total:     len(results),
		Passed:    passed,
		Failed:    len(results) - passed,
		Results:   makeRows(results),
	}

	// os.Create makes a new file (or empties an existing one).
	file, err := os.Create(fileName)
	if err != nil {
		return err
	}
	defer file.Close()

	// Execute fills the template with the data and writes it to the file.
	return page.Execute(file, data)
}

// makeRows adds the total-time text and the chart to every log result.
func makeRows(results []LogResult) []reportRow {
	var rows []reportRow
	for _, r := range results {
		total := formatDuration(r.TotalSec)
		if !r.TotalFromSAS && len(r.Steps) > 0 {
			total += " (sum of steps)"
		}
		rows = append(rows, reportRow{LogResult: r, TotalText: total, Chart: makeChart(r.Steps)})
	}
	return rows
}

// makeChart builds the bar chart for the slowest steps of one log.
func makeChart(steps []Step) Chart {
	top := slowestSteps(steps, chartTopN)
	chart := Chart{
		Width:  chartLabelArea + chartBarArea + chartValueArea,
		Height: len(top)*chartRowHeight + 4,
	}

	// The longest time (real or cpu) gets the full bar length; the rest are
	// scaled to it. cpu can be larger than real when SAS uses several CPUs.
	longest := 0.0
	for _, step := range top {
		// max returns the larger of its arguments (built into Go 1.21+).
		longest = max(longest, step.RealSec, step.CPUSec)
	}

	// Work out the position and size of the bars in each row.
	for i, step := range top {
		realWidth := barWidth(step.RealSec, longest)
		cpuWidth := barWidth(step.CPUSec, longest)
		y := i*chartRowHeight + 2
		chart.Bars = append(chart.Bars, Bar{
			X:         chartLabelArea,
			Y:         y,
			Height:    chartRealBar,
			Width:     realWidth,
			CPUY:      y + chartRealBar + 1,
			CPUHeight: chartCPUBar,
			CPUWidth:  cpuWidth,
			TextY:     y + 13,
			ValueX:    chartLabelArea + max(realWidth, cpuWidth) + 6,
			Label:     step.Name + "  " + lineLabel(step.LineNumber, step.ProgramLine),
			// fmt.Sprintf builds a string from a pattern and values.
			Value:   fmt.Sprintf("%s real / %s cpu", formatDuration(step.RealSec), formatDuration(step.CPUSec)),
			Tooltip: fmt.Sprintf("%s: real %s, cpu %s", step.Name, formatDuration(step.RealSec), formatDuration(step.CPUSec)),
		})
	}
	return chart
}

// barWidth scales a time to a bar length in pixels (at least 1, so it is visible).
func barWidth(sec, longest float64) int {
	width := 0
	if longest > 0 {
		width = int(sec / longest * chartBarArea)
	}
	if width < 1 {
		width = 1
	}
	return width
}

// reportTemplate is the whole HTML page: inline CSS and JS, no internet needed.
// Each log file is one <tbody> with two rows: the summary row and a hidden
// detail row. Sorting moves whole <tbody> blocks, so details stay with their row.
const reportTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
{{if .Refresh}}<meta http-equiv="refresh" content="{{.Refresh}}">{{end}}
<title>sasqc report</title>
<style>
  body { font-family: Arial, sans-serif; margin: 24px; color: #222; }
  h1 { margin-bottom: 4px; }
  .meta { color: #666; margin-bottom: 16px; }
  .summary { font-size: 20px; padding: 12px 16px; border-radius: 6px; margin-bottom: 16px; }
  .summary.ok { background: #e3f6e5; color: #1b6e2a; }
  .summary.bad { background: #fde7e7; color: #a61b1b; }
  .controls { margin-bottom: 12px; }
  .controls input, .controls select { padding: 6px; font-size: 14px; }
  table { border-collapse: collapse; width: 100%; }
  th, td { padding: 8px 10px; border-bottom: 1px solid #ddd; text-align: left; }
  th { background: #f2f2f2; cursor: pointer; user-select: none; }
  th.num, td.num { text-align: right; }
  tr.main { cursor: pointer; }
  tr.main:hover { background: #f7f7f7; }
  .PASS { color: #1b6e2a; font-weight: bold; }
  .FAIL { color: #a61b1b; font-weight: bold; }
  tr.detail td { background: #fafafa; }
  .issues td { border: none; padding: 3px 8px; font-family: Consolas, monospace; font-size: 13px; }
  .sev-HIGH { color: #a61b1b; font-weight: bold; }
  .sev-MEDIUM { color: #9a6700; font-weight: bold; }
  .sev-LOW { color: #0b6e8a; }
  .issues td.help { font-family: Arial, sans-serif; background: #fff8e1; border-left: 3px solid #a61b1b; padding: 6px 10px; line-height: 1.4; }
  .nowrap { white-space: nowrap; }
  .help pre { background: #f4f4f4; padding: 6px 8px; margin: 6px 0 2px; font-size: 12px; }
  h3 { font-size: 14px; margin: 8px 0 4px; }
  svg text { font-size: 12px; font-family: Arial, sans-serif; fill: #333; }
  rect.real, .key.real { fill: #4a7bd0; background: #4a7bd0; }
  rect.cpu, .key.cpu { fill: #e39b3b; background: #e39b3b; }
  .key { display: inline-block; width: 12px; height: 10px; margin: 0 4px 0 12px; }
  .readerror { color: #a61b1b; font-weight: bold; }
</style>
</head>
<body>

<h1>sasqc report</h1>
<div class="meta">Folder: {{.Folder}} &middot; Generated: {{.Generated}}</div>

<div class="summary {{if eq .Failed 0}}ok{{else}}bad{{end}}">
  {{.Passed}} of {{.Total}} logs passed{{if gt .Failed 0}} &middot; {{.Failed}} failed{{end}}
</div>

<div class="controls">
  <input id="search" type="text" placeholder="Filter by file name...">
  <select id="status">
    <option value="">All</option>
    <option value="PASS">PASS only</option>
    <option value="FAIL">FAIL only</option>
  </select>
</div>

<table id="logs">
  <thead>
    <tr>
      <th data-key="name">File</th>
      <th data-key="errors" class="num">ERROR</th>
      <th data-key="warnings" class="num">WARNING</th>
      <th data-key="notes" class="num">Risky NOTE</th>
      <th data-key="runtime" class="num">Run time</th>
      <th data-key="status">Status</th>
    </tr>
  </thead>
  {{range .Results}}
  <tbody data-name="{{.Path}}" data-errors="{{.Errors}}" data-warnings="{{.Warnings}}"
         data-notes="{{.Notes}}" data-runtime="{{.TotalSec}}" data-status="{{if .Passed}}PASS{{else}}FAIL{{end}}">
    <tr class="main">
      <td>{{.Path}}</td>
      <td class="num">{{.Errors}}</td>
      <td class="num">{{.Warnings}}</td>
      <td class="num">{{.Notes}}</td>
      <td class="num">{{.TotalText}}</td>
      <td class="{{if .Passed}}PASS{{else}}FAIL{{end}}">{{if .Passed}}PASS{{else}}FAIL{{end}}</td>
    </tr>
    <tr class="detail" hidden>
      <td colspan="6">
        {{if .ReadError}}
        <p class="readerror">Cannot read file: {{.ReadError}}</p>
        {{else}}
        <h3>Top {{len .Chart.Bars}} slowest steps (by real time)
          <span class="key real"></span>real time <span class="key cpu"></span>cpu time</h3>
        {{if .Chart.Bars}}
        <svg width="{{.Chart.Width}}" height="{{.Chart.Height}}">
          {{range .Chart.Bars}}
          <g>
            <title>{{.Tooltip}}</title>
            <text x="0" y="{{.TextY}}">{{.Label}}</text>
            <rect class="real" x="{{.X}}" y="{{.Y}}" width="{{.Width}}" height="{{.Height}}"></rect>
            <rect class="cpu" x="{{.X}}" y="{{.CPUY}}" width="{{.CPUWidth}}" height="{{.CPUHeight}}"></rect>
            <text x="{{.ValueX}}" y="{{.TextY}}">{{.Value}}</text>
          </g>
          {{end}}
        </svg>
        {{else}}
        No step times found.
        {{end}}
        <h3>Issues</h3>
        {{if .Findings}}
        <table class="issues">
          {{range .Findings}}
          <tr>
            <td class="sev-{{.Rule.Severity}}">{{.Rule.Severity}}</td>
            <td class="nowrap">{{lineLabel .LineNumber .ProgramLine}}</td>
            <td>{{.Text}}</td>
          </tr>
          {{if .Help}}
          <tr>
            <td></td>
            <td colspan="2" class="help">
              <b>Cause:</b> {{.Help.Cause}}<br>
              <b>Fix:</b> {{.Help.Fix}}
              <pre>{{.Help.Example}}</pre>
            </td>
          </tr>
          {{end}}
          {{end}}
        </table>
        {{else}}
        No issues found.
        {{end}}
        {{end}}
      </td>
    </tr>
  </tbody>
  {{end}}
</table>

<script>
  // All log blocks (one <tbody> per log file).
  var table = document.getElementById("logs");
  var blocks = Array.prototype.slice.call(table.tBodies);

  // Click a summary row to show or hide its issues.
  blocks.forEach(function (block) {
    block.rows[0].addEventListener("click", function () {
      block.rows[1].hidden = !block.rows[1].hidden;
    });
  });

  // Click a column header to sort; click again to reverse the order.
  var sortKey = "", sortUp = true;
  table.tHead.addEventListener("click", function (event) {
    var key = event.target.getAttribute("data-key");
    if (!key) return;
    sortUp = (key === sortKey) ? !sortUp : true;
    sortKey = key;
    blocks.sort(function (a, b) {
      var x = a.dataset[key], y = b.dataset[key];
      // Number columns compare as numbers, text columns as text.
      var result = isNaN(x) ? x.localeCompare(y) : Number(x) - Number(y);
      return sortUp ? result : -result;
    });
    blocks.forEach(function (block) { table.appendChild(block); });
  });

  // Hide log blocks that do not match the filter box or status choice.
  function applyFilter() {
    var text = document.getElementById("search").value.toLowerCase();
    var status = document.getElementById("status").value;
    blocks.forEach(function (block) {
      var nameOk = block.dataset.name.toLowerCase().indexOf(text) !== -1;
      var statusOk = status === "" || block.dataset.status === status;
      block.hidden = !(nameOk && statusOk);
    });
  }
  document.getElementById("search").addEventListener("input", applyFilter);
  document.getElementById("status").addEventListener("change", applyFilter);
</script>

</body>
</html>
`
