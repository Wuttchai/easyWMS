package handlers

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"errors"
	"io"
	"strconv"
	"strings"
)

var invalidWorkbook = errors.New("ใช้ไฟล์ .xlsx หนึ่งชีตตามแม่แบบ ไม่ใช้สูตร และตั้งคอลัมน์รหัสเป็นข้อความ")

// Convert the product template into the same validation path as CSV. Never
// extract files, evaluate formulas, or follow workbook links.
func productSheet(src io.ReaderAt, size int64) (io.Reader, error) {
	z, err := zip.NewReader(src, size)
	if err != nil {
		return nil, invalidWorkbook
	}
	var sheet, shared *zip.File
	for _, f := range z.File {
		if f.Name == "xl/sharedStrings.xml" {
			shared = f
		}
		if strings.HasPrefix(f.Name, "xl/worksheets/sheet") && strings.HasSuffix(f.Name, ".xml") {
			if sheet != nil {
				return nil, invalidWorkbook
			}
			sheet = f
		}
	}
	if sheet == nil {
		return nil, invalidWorkbook
	}
	var dictionary []string
	var out bytes.Buffer
	w := csv.NewWriter(&out)
	width := 0
	for _, part := range []*zip.File{shared, sheet} {
		if part == nil {
			continue
		}
		if part.UncompressedSize64 > 16<<20 {
			return nil, invalidWorkbook
		}
		r, e := part.Open()
		if e != nil {
			return nil, invalidWorkbook
		}
		defer r.Close()
		d := xml.NewDecoder(io.LimitReader(r, 16<<20))
		for {
			token, e := d.Token()
			if e == io.EOF {
				break
			}
			if e != nil {
				return nil, invalidWorkbook
			}
			tag, ok := token.(xml.StartElement)
			if !ok {
				continue
			}
			if part == shared && tag.Name.Local == "si" {
				var s struct {
					Text string   `xml:"t"`
					Runs []string `xml:"r>t"`
				}
				if d.DecodeElement(&s, &tag) != nil || len(dictionary) >= 150000 {
					return nil, invalidWorkbook
				}
				dictionary = append(dictionary, s.Text+strings.Join(s.Runs, ""))
			}
			if part != sheet || tag.Name.Local != "row" {
				continue
			}
			var row struct {
				Cells []struct {
					Ref     string  `xml:"r,attr"`
					Type    string  `xml:"t,attr"`
					Value   string  `xml:"v"`
					Inline  string  `xml:"is>t"`
					Formula *string `xml:"f"`
				} `xml:"c"`
			}
			if d.DecodeElement(&row, &tag) != nil || len(row.Cells) > 26 {
				return nil, invalidWorkbook
			}
			if len(row.Cells) == 0 {
				continue
			}
			values := make([]string, 26)
			last := -1
			for _, cell := range row.Cells {
				if len(cell.Ref) < 2 || cell.Ref[1] < '0' || cell.Ref[1] > '9' || cell.Formula != nil {
					return nil, invalidWorkbook
				}
				idx := int(cell.Ref[0]) - int('A')
				if idx <= last || idx >= 26 {
					return nil, invalidWorkbook
				}
				last = idx
				switch cell.Type {
				case "s":
					i, e := strconv.Atoi(cell.Value)
					if e != nil || i < 0 || i >= len(dictionary) {
						return nil, invalidWorkbook
					}
					values[idx] = dictionary[i]
				case "inlineStr":
					values[idx] = cell.Inline
				case "", "n", "str":
					values[idx] = cell.Value
				default:
					return nil, invalidWorkbook
				}
				if len(values[idx]) > 8192 {
					return nil, invalidWorkbook
				}
			}
			if width == 0 {
				width = last + 1
			}
			if last >= width || out.Len() > 8<<20 {
				return nil, invalidWorkbook
			}
			if strings.Join(values[:width], "") == "" {
				continue
			}
			if w.Write(values[:width]) != nil {
				return nil, invalidWorkbook
			}
		}
	}
	w.Flush()
	return &out, w.Error()
}
