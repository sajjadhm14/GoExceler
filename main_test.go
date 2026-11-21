package main

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDefaultWorkbook(t *testing.T) {
	r := httptest.NewRequest("POST", "/generate", strings.NewReader(`{"rows":1000}`))
	w := httptest.NewRecorder()
	generate(w, r)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	z, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		d := xml.NewDecoder(bytes.NewReader(b))
		for {
			_, e := d.Token()
			if e == io.EOF {
				break
			}
			if e != nil {
				t.Fatal(f.Name, e)
			}
		}
		if f.Name == "xl/worksheets/sheet1.xml" {
			found = true
			var sheet struct {
				Rows []struct {
					Cells []struct {
						Type  string `xml:"t,attr"`
						Value string `xml:"is>t"`
					} `xml:"c"`
				} `xml:"sheetData>row"`
			}
			if err = xml.Unmarshal(b, &sheet); err != nil {
				t.Fatal(err)
			}
			if len(sheet.Rows) != 1000 {
				t.Fatal(len(sheet.Rows))
			}
			seen := map[string]bool{}
			for _, row := range sheet.Rows {
				if len(row.Cells) != 1 {
					t.Fatal(row)
				}
				c := row.Cells[0]
				if c.Type != "inlineStr" || len(c.Value) != 11 || !strings.HasPrefix(c.Value, "0912") || seen[c.Value] {
					t.Fatal(c)
				}
				seen[c.Value] = true
			}
		}
	}
	if !found {
		t.Fatal("no worksheet")
	}
}
func TestValidation(t *testing.T) {
	for _, body := range []string{`{"rows":0}`, `{"rows":100001}`, `{"rows":2,"columns":[{"pattern":""}]}`, `broken`} {
		w := httptest.NewRecorder()
		generate(w, httptest.NewRequest("POST", "/generate", strings.NewReader(body)))
		if w.Code != 400 {
			t.Fatal(body, w.Code)
		}
	}
}
func TestCustomColumns(t *testing.T) {
	var b bytes.Buffer
	err := workbook(&b, Request{Rows: 3, Header: true, Columns: []Column{{"عنوان", "<&>"}, {"کد", "AA-####"}}})
	if err != nil {
		t.Fatal(err)
	}
	z, _ := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	for _, f := range z.File {
		if f.Name == "xl/worksheets/sheet1.xml" {
			r, _ := f.Open()
			data, _ := io.ReadAll(r)
			r.Close()
			if strings.Count(string(data), "<row>") != 4 || !strings.Contains(string(data), "&lt;&amp;&gt;") {
				t.Fatal(string(data))
			}
		}
	}
	for i := 0; i < 100; i++ {
		s := randomValue("AA-####")
		if len(s) != 7 || s[0] < 'A' || s[0] > 'Z' || s[3] < '0' || s[3] > '9' {
			t.Fatal(s)
		}
	}
}
