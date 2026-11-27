package main

// This file writes a small, nicely formatted Excel (.xlsx) file.
// An .xlsx file is a zip file with a few XML text files inside.
// We write those XML files ourselves, so no extra package is needed.

import (
	// archive/zip creates the zip file that Excel expects.
	"archive/zip"
	// bytes.Buffer collects text in memory before it is written.
	"bytes"
	// encoding/xml escapes special characters such as < and & for XML.
	"encoding/xml"
	// fmt formats numbers and text.
	"fmt"
	// os creates the file on disk.
	"os"
	// strconv turns numbers into text.
	"strconv"
	// strings has helpers like Join and ReplaceAll.
	"strings"
)

// Cell is one value in a sheet: text, or a number when IsNum is true.
type Cell struct {
	Text  string
	Num   float64
	IsNum bool
}

// Sheet describes one sheet (tab) of the Excel file.
type Sheet struct {
	Name     string      // tab name
	Header   []string    // first row
	Rows     [][]Cell    // data rows
	Widths   []float64   // column widths (in characters); missing = default
	AutoCols int         // the first AutoCols columns are filled by sasqc (grey)
	Dropdown *Dropdown   // optional drop-down list in one column
	Colors   []ColorRule // cells that get a color when they hold a given text
}

// Dropdown is a list of allowed values for one column.
type Dropdown struct {
	Col    int // column number, 0 = first column
	Values []string
}

// ColorRule colors a cell in column Col when its text equals Text.
// Color is one of "green", "red", "yellow", "grey".
type ColorRule struct {
	Col   int
	Text  string
	Color string
}

// colorStyle maps a color name to its number in the styles file (dxfId).
var colorStyle = map[string]int{"green": 0, "red": 1, "yellow": 2, "grey": 3}

// Cell style numbers (they point into cellXfs in stylesXML).
const (
	styleHeader = 1 // bold white text on dark blue
	styleAuto   = 2 // grey background: filled by sasqc
	stylePeople = 3 // white background: typed by people
)

// minFormatRows is how far down (at least) the drop-down and colors reach,
// so rows people add later also get them.
const minFormatRows = 1000

// writeXLSX writes all sheets into one .xlsx file.
func writeXLSX(path string, sheets []Sheet) error {
	// os.Create makes a new file (or empties an existing one).
	file, err := os.Create(path)
	if err != nil {
		return err
	}

	// Write every part, then close the zip and the file.
	err = writeXLSXParts(file, sheets)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	return closeErr
}

// writeXLSXParts writes the XML parts of the workbook into a zip.
func writeXLSXParts(file *os.File, sheets []Sheet) error {
	// zip.NewWriter writes a zip file part by part.
	zw := zip.NewWriter(file)

	// The fixed parts first (in this order, "[Content_Types].xml" first
	// like Excel does), then one part per sheet.
	names := []string{"[Content_Types].xml", "_rels/.rels", "xl/workbook.xml", "xl/_rels/workbook.xml.rels", "xl/styles.xml"}
	texts := []string{contentTypesXML(len(sheets)), rootRelsXML, workbookXML(sheets), workbookRelsXML(len(sheets)), stylesXML}
	for i, sheet := range sheets {
		names = append(names, fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1))
		texts = append(texts, sheetXML(sheet, i == 0))
	}

	// Add each part to the zip.
	for i, name := range names {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		if _, err := w.Write([]byte(texts[i])); err != nil {
			return err
		}
	}
	return zw.Close()
}

// xmlHeader starts every XML part.
const xmlHeader = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"

// Namespaces used in the XML parts.
const (
	nsMain = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"
	nsRel  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	nsPkg  = "http://schemas.openxmlformats.org/package/2006/relationships"
)

// rootRelsXML tells Excel where the workbook is.
const rootRelsXML = xmlHeader + `<Relationships xmlns="` + nsPkg + `">` +
	`<Relationship Id="rId1" Type="` + nsRel + `/officeDocument" Target="xl/workbook.xml"/>` +
	`</Relationships>`

// contentTypesXML lists every part and its type (Excel needs every part listed).
func contentTypesXML(sheetCount int) string {
	// strings.Builder collects text piece by piece; b.String() returns it all.
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">`)
	b.WriteString(`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>`)
	b.WriteString(`<Default Extension="xml" ContentType="application/xml"/>`)
	b.WriteString(`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>`)
	b.WriteString(`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>`)
	for i := 1; i <= sheetCount; i++ {
		// fmt.Fprintf is like Printf, but writes into b instead of the screen.
		fmt.Fprintf(&b, `<Override PartName="/xl/worksheets/sheet%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`, i)
	}
	b.WriteString(`</Types>`)
	return b.String()
}

// workbookXML lists the sheets and the filter range of each sheet.
func workbookXML(sheets []Sheet) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<workbook xmlns="` + nsMain + `" xmlns:r="` + nsRel + `">`)
	b.WriteString(`<bookViews><workbookView/></bookViews><sheets>`)
	for i, sheet := range sheets {
		fmt.Fprintf(&b, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, escapeXML(sheet.Name), i+1, i+1)
	}
	b.WriteString(`</sheets><definedNames>`)

	// Excel stores each sheet's filter range as a hidden name.
	for i, sheet := range sheets {
		quoted := "'" + strings.ReplaceAll(sheet.Name, "'", "''") + "'"
		ref := fmt.Sprintf("%s!$A$1:$%s$%d", quoted, colName(len(sheet.Header)-1), len(sheet.Rows)+1)
		fmt.Fprintf(&b, `<definedName name="_xlnm._FilterDatabase" localSheetId="%d" hidden="1">%s</definedName>`, i, escapeXML(ref))
	}
	b.WriteString(`</definedNames></workbook>`)
	return b.String()
}

// workbookRelsXML links the workbook to its sheets and styles.
func workbookRelsXML(sheetCount int) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<Relationships xmlns="` + nsPkg + `">`)
	for i := 1; i <= sheetCount; i++ {
		fmt.Fprintf(&b, `<Relationship Id="rId%d" Type="%s/worksheet" Target="worksheets/sheet%d.xml"/>`, i, nsRel, i)
	}
	fmt.Fprintf(&b, `<Relationship Id="rId%d" Type="%s/styles" Target="styles.xml"/>`, sheetCount+1, nsRel)
	b.WriteString(`</Relationships>`)
	return b.String()
}

// stylesXML holds fonts, fills, borders, cell styles, and the colors
// used by the color rules. Excel requires fills 0 and 1 to be "none" and "gray125".
const stylesXML = xmlHeader + `<styleSheet xmlns="` + nsMain + `">` +
	`<fonts count="2">` +
	`<font><sz val="11"/><name val="Calibri"/></font>` +
	`<font><b/><sz val="11"/><color rgb="FFFFFFFF"/><name val="Calibri"/></font>` +
	`</fonts>` +
	`<fills count="4">` +
	`<fill><patternFill patternType="none"/></fill>` +
	`<fill><patternFill patternType="gray125"/></fill>` +
	`<fill><patternFill patternType="solid"><fgColor rgb="FF1F4E78"/><bgColor indexed="64"/></patternFill></fill>` +
	`<fill><patternFill patternType="solid"><fgColor rgb="FFF2F2F2"/><bgColor indexed="64"/></patternFill></fill>` +
	`</fills>` +
	`<borders count="2">` +
	`<border><left/><right/><top/><bottom/><diagonal/></border>` +
	`<border><left style="thin"><color rgb="FFD9D9D9"/></left><right style="thin"><color rgb="FFD9D9D9"/></right>` +
	`<top style="thin"><color rgb="FFD9D9D9"/></top><bottom style="thin"><color rgb="FFD9D9D9"/></bottom><diagonal/></border>` +
	`</borders>` +
	`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
	`<cellXfs count="4">` +
	`<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>` +
	`<xf numFmtId="0" fontId="1" fillId="2" borderId="1" xfId="0" applyFont="1" applyFill="1" applyBorder="1" applyAlignment="1"><alignment vertical="center"/></xf>` +
	`<xf numFmtId="0" fontId="0" fillId="3" borderId="1" xfId="0" applyFill="1" applyBorder="1"/>` +
	`<xf numFmtId="0" fontId="0" fillId="0" borderId="1" xfId="0" applyBorder="1"/>` +
	`</cellXfs>` +
	`<cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles>` +
	`<dxfs count="4">` +
	`<dxf><font><color rgb="FF006100"/></font><fill><patternFill><bgColor rgb="FFC6EFCE"/></patternFill></fill></dxf>` +
	`<dxf><font><color rgb="FF9C0006"/></font><fill><patternFill><bgColor rgb="FFFFC7CE"/></patternFill></fill></dxf>` +
	`<dxf><font><color rgb="FF9C5700"/></font><fill><patternFill><bgColor rgb="FFFFEB9C"/></patternFill></fill></dxf>` +
	`<dxf><font><color rgb="FF595959"/></font><fill><patternFill><bgColor rgb="FFEDEDED"/></patternFill></fill></dxf>` +
	`</dxfs>` +
	`</styleSheet>`

// sheetXML writes one sheet. Excel needs the parts in this exact order:
// sheetViews, cols, sheetData, autoFilter, conditionalFormatting,
// dataValidations, pageMargins.
func sheetXML(sheet Sheet, selected bool) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<worksheet xmlns="` + nsMain + `" xmlns:r="` + nsRel + `">`)
	b.WriteString(sheetViewXML(selected))
	b.WriteString(colsXML(sheet.Widths))
	b.WriteString(sheetDataXML(sheet))
	lastCol := colName(len(sheet.Header) - 1)
	fmt.Fprintf(&b, `<autoFilter ref="A1:%s%d"/>`, lastCol, len(sheet.Rows)+1)
	// max (built into Go) returns the larger number.
	lastRow := max(len(sheet.Rows)+1, minFormatRows)
	b.WriteString(colorRulesXML(sheet.Colors, lastRow))
	b.WriteString(dropdownXML(sheet.Dropdown, lastRow))
	b.WriteString(`<pageMargins left="0.7" right="0.7" top="0.75" bottom="0.75" header="0.3" footer="0.3"/>`)
	b.WriteString(`</worksheet>`)
	return b.String()
}

// sheetViewXML freezes the header row so it stays visible when scrolling.
func sheetViewXML(selected bool) string {
	tab := ""
	if selected {
		tab = ` tabSelected="1"`
	}
	return `<sheetViews><sheetView workbookViewId="0"` + tab + `>` +
		`<pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/>` +
		`<selection pane="bottomLeft" activeCell="A2" sqref="A2"/>` +
		`</sheetView></sheetViews>`
}

// colsXML sets the column widths.
func colsXML(widths []float64) string {
	if len(widths) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<cols>`)
	for i, w := range widths {
		fmt.Fprintf(&b, `<col min="%d" max="%d" width="%g" customWidth="1"/>`, i+1, i+1, w)
	}
	b.WriteString(`</cols>`)
	return b.String()
}

// sheetDataXML writes the header row and all data rows.
func sheetDataXML(sheet Sheet) string {
	var b strings.Builder
	b.WriteString(`<sheetData>`)

	// Header row: bold white on blue, a little taller.
	b.WriteString(`<row r="1" ht="20" customHeight="1">`)
	for col, name := range sheet.Header {
		b.WriteString(textCellXML(col, 1, name, styleHeader))
	}
	b.WriteString(`</row>`)

	// Data rows: grey for sasqc columns, white for people columns.
	for i, row := range sheet.Rows {
		rowNum := i + 2
		fmt.Fprintf(&b, `<row r="%d">`, rowNum)
		for col := range sheet.Header {
			style := stylePeople
			if col < sheet.AutoCols {
				style = styleAuto
			}
			b.WriteString(cellXML(col, rowNum, cellAt(row, col), style))
		}
		b.WriteString(`</row>`)
	}
	b.WriteString(`</sheetData>`)
	return b.String()
}

// cellAt returns the cell in a row, or an empty cell if the row is shorter.
func cellAt(row []Cell, col int) Cell {
	if col < len(row) {
		return row[col]
	}
	return Cell{}
}

// cellXML writes one cell as a number, text, or an empty styled cell.
func cellXML(col, row int, cell Cell, style int) string {
	if cell.IsNum {
		// strconv.FormatFloat with 'f' and -1 writes the shortest exact number, e.g. "2".
		number := strconv.FormatFloat(cell.Num, 'f', -1, 64)
		return fmt.Sprintf(`<c r="%s%d" s="%d"><v>%s</v></c>`, colName(col), row, style, number)
	}
	if cell.Text == "" {
		return fmt.Sprintf(`<c r="%s%d" s="%d"/>`, colName(col), row, style)
	}
	return textCellXML(col, row, cell.Text, style)
}

// textCellXML writes a text cell. The text is stored inside the cell ("inlineStr").
func textCellXML(col, row int, text string, style int) string {
	return fmt.Sprintf(`<c r="%s%d" s="%d" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`,
		colName(col), row, style, escapeXML(text))
}

// colorRulesXML writes the color rules ("conditional formatting"), so a cell's
// color follows its text even after people change it in Excel.
func colorRulesXML(rules []ColorRule, lastRow int) string {
	var b strings.Builder
	for i, rule := range rules {
		ref := fmt.Sprintf("%s2:%s%d", colName(rule.Col), colName(rule.Col), lastRow)
		// Inside an Excel formula, a quote in text is written twice.
		formula := `"` + strings.ReplaceAll(rule.Text, `"`, `""`) + `"`
		fmt.Fprintf(&b, `<conditionalFormatting sqref="%s"><cfRule type="cellIs" dxfId="%d" priority="%d" operator="equal"><formula>%s</formula></cfRule></conditionalFormatting>`,
			ref, colorStyle[rule.Color], i+1, escapeXML(formula))
	}
	return b.String()
}

// dropdownXML writes the drop-down list of allowed values for one column.
func dropdownXML(d *Dropdown, lastRow int) string {
	if d == nil {
		return ""
	}
	ref := fmt.Sprintf("%s2:%s%d", colName(d.Col), colName(d.Col), lastRow)
	list := `"` + strings.Join(d.Values, ",") + `"`
	return fmt.Sprintf(`<dataValidations count="1"><dataValidation type="list" allowBlank="1" showErrorMessage="1" sqref="%s"><formula1>%s</formula1></dataValidation></dataValidations>`,
		ref, escapeXML(list))
}

// colName turns a column number into Excel letters: 0 -> A, 25 -> Z, 26 -> AA.
func colName(col int) string {
	name := ""
	for col >= 0 {
		name = string(rune('A'+col%26)) + name
		col = col/26 - 1
	}
	return name
}

// escapeXML replaces characters that have a special meaning in XML.
func escapeXML(text string) string {
	var b bytes.Buffer
	// xml.EscapeText writes text with <, >, &, quotes, and newlines escaped.
	xml.EscapeText(&b, []byte(text))
	return b.String()
}
