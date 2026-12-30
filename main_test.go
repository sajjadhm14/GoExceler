package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"io"
	"net/http/httptest"
	"testing"
)

func TestPTP(t *testing.T) {
	for _, header := range []bool{false, true} {
		message := "سلام A a # <&>\nخط دوم"
		body, _ := json.Marshal(Request{Rows: 3, PTP: true, Message: message, Header: header, Columns: []Column{{"شماره", "0912#######"}, {"کد", "fixed"}}})
		w := httptest.NewRecorder()
		generate(w, httptest.NewRequest("POST", "/generate", bytes.NewReader(body)))
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		if w.Header().Get("Content-Disposition") != `attachment; filename="3.xlsx"` {
			t.Fatal(w.Header())
		}
		z, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, f := range z.File {
			if f.Name != "xl/worksheets/sheet1.xml" {
				continue
			}
			found = true
			r, _ := f.Open()
			data, _ := io.ReadAll(r)
			r.Close()
			var sheet struct {
				Rows []struct {
					Cells []struct {
						Value string `xml:"is>t"`
					} `xml:"c"`
				} `xml:"sheetData>row"`
			}
			if err = xml.Unmarshal(data, &sheet); err != nil {
				t.Fatal(err)
			}
			offset := 0
			if header {
				offset = 1
				if sheet.Rows[0].Cells[1].Value != "متن پیام" {
					t.Fatal("header")
				}
			}
			if len(sheet.Rows) != 3+offset {
				t.Fatal("row count")
			}
			for _, row := range sheet.Rows[offset:] {
				if len(row.Cells) != 3 || row.Cells[1].Value != message || row.Cells[2].Value != "fixed" {
					t.Fatal(row)
				}
			}
		}
		if !found {
			t.Fatal("missing sheet")
		}
	}
}
func TestPTPValidationAndDefault(t *testing.T) {
	for _, tc := range []struct {
		body string
		code int
	}{{`{"rows":2,"ptp":true,"message":"  "}`, 400}, {`{"rows":2,"ptp":true,"message":"\u0000"}`, 400}, {`{"rows":2}`, 200}, {`{"rows":2,"ptp":true,"message":"سلام"}`, 200}} {
		w := httptest.NewRecorder()
		generate(w, httptest.NewRequest("POST", "/generate", bytes.NewBufferString(tc.body)))
		if w.Code != tc.code {
			t.Fatal(tc, w.Code, w.Body.String())
		}
	}
}
