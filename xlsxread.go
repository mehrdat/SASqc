package main

// This file reads an .xlsx file back, also after people saved it in Excel.
// Excel may store text in a shared list, skip empty cells, and reorder sheets,
// so we find sheets by name and cells by their address (like "B3").

import (
	// archive/zip opens the zip file that an .xlsx really is.
	"archive/zip"
	// encoding/xml reads XML text into Go structs.
	"encoding/xml"
	// fmt builds error messages.
	"fmt"
	// io.ReadAll reads a whole part of the zip into memory.
	"io"
	// path (not path/filepath) joins paths INSIDE the zip, which always use "/".
	"path"
	// strconv turns text into numbers.
	"strconv"
	// strings has helpers like TrimPrefix.
	"strings"
)

// xlsxWorkbook is the list of sheets in xl/workbook.xml.
type xlsxWorkbook struct {
	Sheets []struct {
		Name string `xml:"name,attr"`
		RID  string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
	} `xml:"sheets>sheet"`
}

// xlsxRels is the list of links in xl/_rels/workbook.xml.rels.
type xlsxRels struct {
	Rels []struct {
		ID     string `xml:"Id,attr"`
		Target string `xml:"Target,attr"`
	} `xml:"Relationship"`
}

// xlsxText is text that may be plain (<t>) or split into styled runs (<r><t>).
type xlsxText struct {
	T    string `xml:"t"`
	Runs []struct {
		T string `xml:"t"`
	} `xml:"r"`
}

// xlsxSharedStrings is the shared text list in xl/sharedStrings.xml.
type xlsxSharedStrings struct {
	Items []xlsxText `xml:"si"`
}

// xlsxSheet is the cell data of one sheet.
type xlsxSheet struct {
	Rows []struct {
		R     int `xml:"r,attr"`
		Cells []struct {
			R      string   `xml:"r,attr"`
			T      string   `xml:"t,attr"`
			V      string   `xml:"v"`
			Inline xlsxText `xml:"is"`
		} `xml:"c"`
	} `xml:"sheetData>row"`
}

// readXLSX reads every sheet of an .xlsx file.
// It returns sheet name -> rows; each row is a list of cell texts.
// All rows of a sheet have the same length; missing cells are "".
func readXLSX(fileName string) (map[string][][]string, error) {
	// zip.OpenReader opens a zip file for reading.
	zr, err := zip.OpenReader(fileName)
	if err != nil {
		return nil, fmt.Errorf("%s is not a readable .xlsx file: %w", fileName, err)
	}
	defer zr.Close()

	// Find the file of each sheet, and the shared text list.
	sheetFiles, err := findSheetFiles(&zr.Reader)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", fileName, err)
	}
	shared, err := readSharedStrings(&zr.Reader)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", fileName, err)
	}

	// Read each sheet into a table of text.
	result := map[string][][]string{}
	for name, partName := range sheetFiles {
		var sheet xlsxSheet
		if err := readXMLPart(&zr.Reader, partName, &sheet); err != nil {
			return nil, fmt.Errorf("%s: sheet %q: %w", fileName, name, err)
		}
		result[name] = sheetTable(sheet, shared)
	}
	return result, nil
}

// findSheetFiles returns sheet name -> part name inside the zip
// (for example "Programs" -> "xl/worksheets/sheet2.xml").
func findSheetFiles(zr *zip.Reader) (map[string]string, error) {
	// Read the sheet list and the links from sheet ids to part names.
	var book xlsxWorkbook
	if err := readXMLPart(zr, "xl/workbook.xml", &book); err != nil {
		return nil, err
	}
	var rels xlsxRels
	if err := readXMLPart(zr, "xl/_rels/workbook.xml.rels", &rels); err != nil {
		return nil, err
	}
	targets := map[string]string{}
	for _, rel := range rels.Rels {
		targets[rel.ID] = rel.Target
	}

	// A target starting with "/" is from the zip root; otherwise it is under "xl/".
	files := map[string]string{}
	for _, sheet := range book.Sheets {
		target := targets[sheet.RID]
		if strings.HasPrefix(target, "/") {
			files[sheet.Name] = strings.TrimPrefix(target, "/")
		} else {
			// path.Join joins with "/" and cleans "a/../b" style paths.
			files[sheet.Name] = path.Join("xl", target)
		}
	}
	return files, nil
}

// readSharedStrings reads the shared text list (it may not exist).
func readSharedStrings(zr *zip.Reader) ([]string, error) {
	if findPart(zr, "xl/sharedStrings.xml") == nil {
		return nil, nil
	}
	var sst xlsxSharedStrings
	if err := readXMLPart(zr, "xl/sharedStrings.xml", &sst); err != nil {
		return nil, err
	}
	var texts []string
	for _, item := range sst.Items {
		texts = append(texts, item.text())
	}
	return texts, nil
}

// text returns the full text: the plain part plus all styled runs.
func (x xlsxText) text() string {
	text := x.T
	for _, run := range x.Runs {
		text += run.T
	}
	return text
}

// sheetTable turns the cells of a sheet into a table of text.
func sheetTable(sheet xlsxSheet, shared []string) [][]string {
	// Collect every cell by its row and column number.
	cells := map[[2]int]string{}
	maxRow, maxCol := 0, 0
	for i, row := range sheet.Rows {
		rowNum := row.R
		if rowNum == 0 {
			rowNum = i + 1 // row number left out: count rows instead
		}
		for j, c := range row.Cells {
			col := j
			if c.R != "" {
				col = colNumber(c.R)
			}
			cells[[2]int{rowNum, col}] = cellText(c.T, c.V, c.Inline, shared)
			// max (built into Go) returns the larger number.
			maxRow = max(maxRow, rowNum)
			maxCol = max(maxCol, col+1)
		}
	}

	// Build the table, filling missing cells with "".
	table := make([][]string, maxRow)
	for r := range table {
		table[r] = make([]string, maxCol)
		for c := range table[r] {
			table[r][c] = cells[[2]int{r + 1, c}]
		}
	}
	return table
}

// cellText returns the text of one cell, based on its type attribute.
func cellText(cellType, value string, inline xlsxText, shared []string) string {
	switch cellType {
	case "s": // index into the shared text list
		index, err := strconv.Atoi(value)
		if err != nil || index < 0 || index >= len(shared) {
			return ""
		}
		return shared[index]
	case "inlineStr": // text stored inside the cell
		return inline.text()
	default: // number, formula result, or true/false
		return value
	}
}

// colNumber turns a cell address like "B3" into a column number (B -> 1).
func colNumber(ref string) int {
	col := 0
	for _, ch := range ref {
		if ch < 'A' || ch > 'Z' {
			break
		}
		col = col*26 + int(ch-'A'+1)
	}
	return col - 1
}

// findPart returns the zip entry with this name, or nil.
func findPart(zr *zip.Reader, name string) *zip.File {
	for _, f := range zr.File {
		if f.Name == name {
			return f
		}
	}
	return nil
}

// readXMLPart reads one XML part of the zip into a Go struct.
func readXMLPart(zr *zip.Reader, name string, into any) error {
	part := findPart(zr, name)
	if part == nil {
		return fmt.Errorf("missing part %s", name)
	}
	reader, err := part.Open()
	if err != nil {
		return err
	}
	defer reader.Close()
	data, err := io.ReadAll(reader)
	if err != nil {
		return err
	}
	// xml.Unmarshal fills the struct from the XML text.
	return xml.Unmarshal(data, into)
}
