package main

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"log"
	"math/big"
	"net/http"
	"os"
	"strings"
	"time"
)

//go:embed index.html
var page []byte

type Column struct {
	Name    string `json:"name"`
	Pattern string `json:"pattern"`
}
type Request struct {
	Rows    int      `json:"rows"`
	Columns []Column `json:"columns"`
	Header  bool     `json:"header"`
	PTP     bool     `json:"ptp"`
	Message string   `json:"message"`
}

func randomValue(pattern string) string {
	var b strings.Builder
	for _, c := range pattern {
		alphabet := ""
		switch c {
		case '#':
			alphabet = "0123456789"
		case 'A':
			alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
		case 'a':
			alphabet = "abcdefghijklmnopqrstuvwxyz"
		}
		if alphabet == "" {
			b.WriteRune(c)
		} else {
			n, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
			if err != nil {
				panic(err)
			}
			b.WriteByte(alphabet[n.Int64()])
		}
	}
	return b.String()
}
func escape(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func workbook(w io.Writer, req Request) error {
	z := zip.NewWriter(w)
	files := map[string]string{
		"[Content_Types].xml":        `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/></Types>`,
		"_rels/.rels":                `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`,
		"xl/workbook.xml":            `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Contacts" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/></Relationships>`,
	}
	for name, body := range files {
		f, err := z.Create(name)
		if err != nil {
			return err
		}
		if _, err = io.WriteString(f, body); err != nil {
			return err
		}
	}
	f, err := z.Create("xl/worksheets/sheet1.xml")
	if err != nil {
		return err
	}
	if _, err = io.WriteString(f, `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`); err != nil {
		return err
	}
	writeRow := func(values []string) error {
		var b strings.Builder
		b.WriteString("<row>")
		for _, v := range values {
			fmt.Fprintf(&b, `<c t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, escape(v))
		}
		b.WriteString("</row>")
		_, e := io.WriteString(f, b.String())
		return e
	}
	if req.Header {
		values := make([]string, len(req.Columns))
		for i, c := range req.Columns {
			values[i] = c.Name
		}
		if req.PTP {
			values = append(values[:1], append([]string{"متن پیام"}, values[1:]...)...)
		}
		if err = writeRow(values); err != nil {
			return err
		}
	}
	seen := make(map[string]bool, req.Rows)
	for row := 0; row < req.Rows; row++ {
		values := make([]string, len(req.Columns))
		for i, c := range req.Columns {
			values[i] = randomValue(c.Pattern)
		}
		if req.Columns[0].Pattern == "0912#######" {
			for seen[values[0]] {
				values[0] = randomValue(req.Columns[0].Pattern)
			}
			seen[values[0]] = true
		}
		if req.PTP {
			values = append(values[:1], append([]string{req.Message}, values[1:]...)...)
		}
		if err = writeRow(values); err != nil {
			return err
		}
	}
	if _, err = io.WriteString(f, "</sheetData></worksheet>"); err != nil {
		return err
	}
	return z.Close()
}
func generate(w http.ResponseWriter, r *http.Request) {
	var req Request
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536))
	if d.Decode(&req) != nil {
		http.Error(w, "درخواست نامعتبر است.", 400)
		return
	}
	if req.Rows < 1 || req.Rows > 100000 {
		http.Error(w, "تعداد ردیف باید بین ۱ و ۱۰۰٬۰۰۰ باشد.", 400)
		return
	}
	if len(req.Columns) == 0 {
		req.Columns = []Column{{"شماره موبایل", "0912#######"}}
	}
	columnCount := len(req.Columns)
	if req.PTP {
		columnCount++
		if strings.TrimSpace(req.Message) == "" || len([]rune(req.Message)) > 2000 || strings.ContainsAny(req.Message, "\x00\x01\x02\x03\x04\x05\x06\x07\x08\x0b\x0c\x0e\x0f\x10\x11\x12\x13\x14\x15\x16\x17\x18\x19\x1a\x1b\x1c\x1d\x1e\x1f") {
			http.Error(w, "متن PTP را وارد کنید؛ حداکثر ۲۰۰۰ کاراکتر مجاز است.", 400)
			return
		}
	}
	if columnCount > 20 || req.Rows*columnCount > 500000 {
		http.Error(w, "حداکثر ۲۰ ستون و ۵۰۰٬۰۰۰ سلول مجاز است.", 400)
		return
	}
	for _, c := range req.Columns {
		if strings.TrimSpace(c.Pattern) == "" || len(c.Pattern) > 200 || len(c.Name) > 100 || strings.ContainsAny(c.Pattern+c.Name, "\x00\x01\x02\x03\x04\x05\x06\x07\x08\x0b\x0c\x0e\x0f\x10\x11\x12\x13\x14\x15\x16\x17\x18\x19\x1a\x1b\x1c\x1d\x1e\x1f") {
			http.Error(w, "نام یا الگوی ستون نامعتبر است.", 400)
			return
		}
	}
	var b bytes.Buffer
	if err := workbook(&b, req); err != nil {
		log.Print(err)
		http.Error(w, "ساخت فایل انجام نشد.", 500)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%d.xlsx"`, req.Rows))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(b.Bytes())
}
func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(page)
	})
	mux.HandleFunc("POST /generate", generate)
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	log.Printf("Exceler: http://%s", addr)
	log.Fatal((&http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 120 * time.Second, IdleTimeout: 60 * time.Second}).ListenAndServe())
}
