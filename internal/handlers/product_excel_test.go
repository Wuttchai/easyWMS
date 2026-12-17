package handlers

import (
	"bytes"
	"testing"
)

func TestProductExcelRoundTrip(t *testing.T) {
	data, err := excelWorkbook("Products", []string{"sku", "name", "barcode", "min_stock", "max_stock"}, [][]string{{"001", "ทดสอบ & <สินค้า>", "0000123", "1", "12"}}, -1)
	if err != nil {
		t.Fatal(err)
	}
	r, err := productSheet(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := readProductsCSV(r)
	if err != nil || len(rows) != 1 || rows[0].SKU != "001" || rows[0].Name != "ทดสอบ & <สินค้า>" || rows[0].Barcode != "0000123" || rows[0].MaxStock != 12 {
		t.Fatal(rows, err)
	}
}
