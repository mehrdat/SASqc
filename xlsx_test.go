package main

import (
	// archive/zip builds a fake Excel file inside the test.
	"archive/zip"
	// os creates temporary test files.
	"os"
	// path/filepath builds file paths for Windows and Linux.
	"path/filepath"
	// reflect.DeepEqual compares two tables cell by cell.
	"reflect"
	"testing"
)

// TestXLSXRoundTrip writes a file and reads it back.
func TestXLSXRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.xlsx")
	sheets := []Sheet{{
		Name:   "Programs",
		Header: []string{"Program", "Errors", "Note"},
		Rows: [][]Cell{
			{{Text: "t_demog"}, {Num: 2, IsNum: true}, {Text: "a < b & \"c\""}},
			{{Text: "t_ae"}, {Num: 0, IsNum: true}, {}},
		},
		Widths:   []float64{20, 8, 40},
		AutoCols: 2,
		Dropdown: &Dropdown{Col: 2, Values: []string{"A", "B"}},
		Colors:   []ColorRule{{Col: 2, Text: "A", Color: "green"}},
	}, {
		Name:   "Run history",
		Header: []string{"When"},
		Rows:   [][]Cell{{{Text: "2026-11-25 10:42:05"}}},
	}}
	if err := writeXLSX(path, sheets); err != nil {
		t.Fatal(err)
	}

	got, err := readXLSX(path)
	if err != nil {
		t.Fatal(err)
	}
	wantPrograms := [][]string{
		{"Program", "Errors", "Note"},
		{"t_demog", "2", "a < b & \"c\""},
		{"t_ae", "0", ""},
	}
	if !reflect.DeepEqual(got["Programs"], wantPrograms) {
		t.Errorf("Programs:\n got %q\nwant %q", got["Programs"], wantPrograms)
	}
	if got["Run history"][1][0] != "2026-11-25 10:42:05" {
		t.Errorf("Run history: got %q", got["Run history"])
	}
}

// TestReadExcelStyleFile reads a file shaped like one Excel saved:
// shared strings (one with rich text), a date serial, an absolute
// Target path, "Programs" as the second sheet, and empty cells left out.
func TestReadExcelStyleFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "excel.xlsx")
	writeZip(t, path, map[string]string{
		"xl/workbook.xml": `<?xml version="1.0" encoding="UTF-8"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
<sheets><sheet name="Other" sheetId="1" r:id="rId1"/><sheet name="Programs" sheetId="2" r:id="rId2"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>
<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="/xl/worksheets/sheet2.xml"/>
</Relationships>`,
		"xl/sharedStrings.xml": `<?xml version="1.0" encoding="UTF-8"?>
<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
<si><t>Program</t></si><si><t>Note</t></si><si><t>Date</t></si>
<si><r><t>PSA </t></r><r><rPr><b/></rPr><t>differs</t></r></si><si><t>t_demog</t></si></sst>`,
		"xl/worksheets/sheet1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData/></worksheet>`,
		"xl/worksheets/sheet2.xml": `<?xml version="1.0" encoding="UTF-8"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>
<row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c><c r="D1" t="s"><v>2</v></c></row>
<row r="3"><c r="A3" t="s"><v>4</v></c><c r="B3" t="s"><v>3</v></c><c r="D3" s="1"><v>46351</v></c></row>
</sheetData></worksheet>`,
	})

	got, err := readXLSX(path)
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"Program", "Note", "", "Date"},
		{"", "", "", ""},
		{"t_demog", "PSA differs", "", "46351"},
	}
	if !reflect.DeepEqual(got["Programs"], want) {
		t.Errorf("got  %q\nwant %q", got["Programs"], want)
	}
}

// TestReadXLSXGarbage checks that a file that is not an xlsx gives an error.
func TestReadXLSXGarbage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.xlsx")
	os.WriteFile(path, []byte("this is not a zip file"), 0o644)
	if _, err := readXLSX(path); err == nil {
		t.Error("want an error for a garbage file")
	}
}

// writeZip writes a zip file with the given file names and contents.
func writeZip(t *testing.T, path string, files map[string]string) {
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	zw := zip.NewWriter(file)
	for name, text := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(text))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
}
