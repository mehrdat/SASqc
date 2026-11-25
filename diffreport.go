package main

import (
	// fmt formats numbers as text.
	"fmt"
	// html/template fills the HTML page and escapes log text safely.
	"html/template"
	// os creates the report file.
	"os"
	// time gives the current date and time for the header.
	"time"
)

// diffPage is everything the diff HTML template needs.
type diffPage struct {
	DiffResult           // all fields of DiffResult are available
	Generated     string // date and time the report was made
	OldTotalText  string // e.g. "0.98 s"
	NewTotalText  string // e.g. "2.40 s"
	TimeChange    string // e.g. "+1.42 s (+144.9%)"
	DatasetRows   []datasetRow
	WorseDatasets int
	StepRows      []stepRow
	WorseSteps    int
}

// stepRow is one step line in the report, with text ready to show.
type stepRow struct {
	StepChange
	OldLine    string // e.g. "line 41 (program line 12)", or "-"
	NewLine    string
	OldTime    string // e.g. "0.02 s", or "-"
	NewTime    string
	ChangeText string // e.g. "+1.42 s (+144.9%)"
	Status     string // "same", "slower", "faster", "added", or "removed"
}

// datasetRow is one data set line in the report, with text ready to show.
type datasetRow struct {
	DatasetChange
	OldText    string // old count, or "-" if not created
	NewText    string // new count, or "-" if not created
	ChangeText string // e.g. "-2" or "+5"
}

// writeDiffReport writes the diff HTML report.
func writeDiffReport(fileName string, diff DiffResult) error {
	// Funcs makes our Go function lineLabel usable inside the template.
	page := template.Must(template.New("diff").Funcs(template.FuncMap{"lineLabel": lineLabel}).Parse(diffTemplate))

	// Prepare the text shown on the page.
	data := diffPage{
		DiffResult:   diff,
		Generated:    time.Now().Format("2006-01-02 15:04"),
		OldTotalText: formatDuration(diff.OldTotal),
		NewTotalText: formatDuration(diff.NewTotal),
		TimeChange:   timeChangeText(diff.OldTotal, diff.NewTotal),
	}
	for _, d := range diff.Datasets {
		data.DatasetRows = append(data.DatasetRows, makeDatasetRow(d))
		if d.Worse {
			data.WorseDatasets++
		}
	}
	for _, step := range diff.Steps {
		data.StepRows = append(data.StepRows, makeStepRow(step))
		if step.Worse {
			data.WorseSteps++
		}
	}

	// Create the file and fill in the template.
	file, err := os.Create(fileName)
	if err != nil {
		return err
	}
	defer file.Close()
	return page.Execute(file, data)
}

// makeDatasetRow turns one data set change into text for the table.
func makeDatasetRow(d DatasetChange) datasetRow {
	row := datasetRow{DatasetChange: d, OldText: "-", NewText: "-", ChangeText: ""}
	// fmt.Sprint turns a number into text.
	if d.InOld {
		row.OldText = fmt.Sprint(d.OldObs)
	}
	if d.InNew {
		row.NewText = fmt.Sprint(d.NewObs)
	}
	// Show the difference only when the data set is in both logs.
	if d.InOld && d.InNew && d.NewObs != d.OldObs {
		// %+d always shows the sign, e.g. "+5" or "-2".
		row.ChangeText = fmt.Sprintf("%+d", d.NewObs-d.OldObs)
	}
	return row
}

// makeStepRow turns one step change into text for the table.
func makeStepRow(c StepChange) stepRow {
	row := stepRow{StepChange: c, OldLine: "-", NewLine: "-", OldTime: "-", NewTime: "-"}
	if c.InOld {
		row.OldLine = lineLabel(c.OldStep.LineNumber, c.OldStep.ProgramLine)
		row.OldTime = formatDuration(c.OldStep.RealSec)
	}
	if c.InNew {
		row.NewLine = lineLabel(c.NewStep.LineNumber, c.NewStep.ProgramLine)
		row.NewTime = formatDuration(c.NewStep.RealSec)
	}

	// Decide the status word shown in the last column.
	switch {
	case !c.InOld:
		row.Status = "added"
	case !c.InNew:
		row.Status = "removed"
	case c.Worse:
		row.Status = "slower"
	case isSlower(c.NewStep.RealSec, c.OldStep.RealSec):
		// Same rule the other way round: clearly faster.
		row.Status = "faster"
	default:
		row.Status = "same"
	}

	// Show the time difference only when the step is in both logs.
	if c.InOld && c.InNew {
		row.ChangeText = timeChangeText(c.OldStep.RealSec, c.NewStep.RealSec)
	}
	return row
}

// timeChangeText shows the run time difference, e.g. "+1.42 s (+144.9%)".
func timeChangeText(oldSec, newSec float64) string {
	diff := newSec - oldSec
	// Show the sign ourselves, because formatDuration only shows positive times.
	sign := "+"
	if diff < 0 {
		sign = "-"
		diff = -diff
	}
	text := sign + formatDuration(diff)
	if oldSec > 0 {
		// %+.1f%% shows a signed number with 1 decimal and a "%" sign.
		text += fmt.Sprintf(" (%+.1f%%)", percentChange(oldSec, newSec))
	}
	return text
}

// diffTemplate is the whole diff HTML page: inline CSS, no JS, no internet.
const diffTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>sasqc diff report</title>
<style>
  body { font-family: Arial, sans-serif; margin: 24px; color: #222; }
  h1 { margin-bottom: 4px; }
  h2 { margin-top: 28px; font-size: 18px; }
  .meta { color: #666; margin-bottom: 16px; line-height: 1.5; }
  .summary { font-size: 20px; padding: 12px 16px; border-radius: 6px; }
  .summary.ok { background: #e3f6e5; color: #1b6e2a; }
  .summary.bad { background: #fde7e7; color: #a61b1b; }
  table { border-collapse: collapse; width: 100%; }
  th, td { padding: 6px 10px; border-bottom: 1px solid #ddd; text-align: left; }
  th { background: #f2f2f2; }
  td.num, th.num { text-align: right; }
  td.msg { font-family: Consolas, monospace; font-size: 13px; }
  tr.worse td { background: #fde7e7; color: #a61b1b; font-weight: bold; }
  tr.changed td { background: #fff4d6; color: #8a5a00; }
  tr.better td { background: #e3f6e5; color: #1b6e2a; }
  .none { color: #666; }
  .nowrap { white-space: nowrap; }
</style>
</head>
<body>

<h1>sasqc diff report</h1>
<div class="meta">
  Old: {{.OldPath}}<br>
  New: {{.NewPath}}<br>
  Generated: {{.Generated}}
</div>

<div class="summary {{if eq .WorseCount 0}}ok{{else}}bad{{end}}">
  {{if eq .WorseCount 0}}Nothing got worse.{{else}}{{.WorseCount}} thing(s) got worse.{{end}}
</div>

<h2>Run time</h2>
<table>
  <tr><th>Old</th><th>New</th><th>Change</th></tr>
  <tr class="{{if .TimeWorse}}worse{{end}}">
    <td>{{.OldTotalText}}</td><td>{{.NewTotalText}}</td><td>{{.TimeChange}}</td>
  </tr>
</table>

<h2>Run time per step ({{.WorseSteps}} slower)</h2>
{{if .StepRows}}
<table>
  <tr><th>Step</th><th>Old line</th><th>New line</th><th class="num">Old</th><th class="num">New</th><th class="num">Change</th><th>Status</th></tr>
  {{range .StepRows}}
  <tr class="{{if .Worse}}worse{{else if eq .Status "faster"}}better{{end}}">
    <td>{{.Name}}</td>
    <td>{{.OldLine}}</td>
    <td>{{.NewLine}}</td>
    <td class="num">{{.OldTime}}</td>
    <td class="num">{{.NewTime}}</td>
    <td class="num">{{.ChangeText}}</td>
    <td>{{.Status}}</td>
  </tr>
  {{end}}
</table>
{{else}}
<p class="none">No steps found.</p>
{{end}}

<h2>New ERRORs and WARNINGs ({{len .NewMessages}})</h2>
{{if .NewMessages}}
<table>
  <tr><th>Type</th><th>Line (new log)</th><th>Message</th></tr>
  {{range .NewMessages}}
  <tr class="worse"><td>{{.Kind}}</td><td class="nowrap">{{lineLabel .LineNumber .ProgramLine}}</td><td class="msg">{{.Text}}</td></tr>
  {{end}}
</table>
{{else}}
<p class="none">None.</p>
{{end}}

<h2>Removed ERRORs and WARNINGs ({{len .RemovedMessages}})</h2>
{{if .RemovedMessages}}
<table>
  <tr><th>Type</th><th>Line (old log)</th><th>Message</th></tr>
  {{range .RemovedMessages}}
  <tr class="better"><td>{{.Kind}}</td><td class="nowrap">{{lineLabel .LineNumber .ProgramLine}}</td><td class="msg">{{.Text}}</td></tr>
  {{end}}
</table>
{{else}}
<p class="none">None.</p>
{{end}}

<h2>Observations per data set ({{.WorseDatasets}} worse)</h2>
{{if .DatasetRows}}
<table>
  <tr><th>Data set</th><th class="num">Old</th><th class="num">New</th><th class="num">Change</th><th>Status</th></tr>
  {{range .DatasetRows}}
  <tr class="{{if .Worse}}worse{{else if eq .Status "more"}}changed{{end}}">
    <td>{{.Name}}</td>
    <td class="num">{{.OldText}}</td>
    <td class="num">{{.NewText}}</td>
    <td class="num">{{.ChangeText}}</td>
    <td>{{.Status}}</td>
  </tr>
  {{end}}
</table>
{{else}}
<p class="none">No data sets found.</p>
{{end}}

</body>
</html>
`
