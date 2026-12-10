package handlers

import (
	"bytes"
	"easywms-demo-v3/internal/models"
	"easywms-demo-v3/internal/testdb"
	"github.com/gin-gonic/gin"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProductsCSVValidation(t *testing.T) {
	for _, input := range []string{
		"name\nMissing SKU\n", "sku,name\nA,\n", "sku,name\nA,One\nA,Two\n",
		"sku,name,min_stock\nA,One,NaN\n", "sku,name,min_stock\nA,One,-1\n",
		"sku,name,min_stock\nA,One,Infinity\n", "sku,name\nA,One,extra\n",
		"sku,name,sku\nA,One,A\n", "sku,name\n",
	} {
		if _, err := readProductsCSV(strings.NewReader(input)); err == nil {
			t.Errorf("accepted invalid CSV: %q", input)
		}
	}
	rows, err := readProductsCSV(strings.NewReader("\ufeffsku,name,min_stock\nA,Product,1.5\n"))
	if err != nil || len(rows) != 1 || rows[0].MinStock != 1.5 || rows[0].Unit != "PCS" {
		t.Fatalf("rows=%+v err=%v", rows, err)
	}
}

func TestImportProductsAtomic(t *testing.T) {
	db := testdb.Open(t)
	p := models.Product{SKU: "EXISTING", Name: "Original"}
	if err := db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("ALTER TABLE products ADD CONSTRAINT test_name CHECK (name <> 'Rejected')").Error; err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	h := Handler{DB: db}
	router.POST("/import", h.ImportProductsCSV)
	send := func(csv string) int {
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		file, err := writer.CreateFormFile("file", "products.csv")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = file.Write([]byte(csv)); err != nil {
			t.Fatal(err)
		}
		writer.Close()
		req := httptest.NewRequest("POST", "/import", &body)
		req.Header.Set("Content-Type", writer.FormDataContentType())
		result := httptest.NewRecorder()
		router.ServeHTTP(result, req)
		return result.Code
	}
	if code := send("sku,name\nEXISTING,Changed\nNEW,Rejected\n"); code != 500 {
		t.Fatal(code)
	}
	var saved models.Product
	if err := db.First(&saved, "id=?", p.ID).Error; err != nil {
		t.Fatal(err)
	}
	var count int64
	db.Model(&models.Product{}).Count(&count)
	if saved.Name != "Original" || count != 1 {
		t.Fatalf("partial import: %+v count=%d", saved, count)
	}
	if code := send("sku,name\nEXISTING,Changed\nNEW,Accepted\n"); code != 200 {
		t.Fatal(code)
	}
	db.First(&saved, "id=?", p.ID)
	db.Model(&models.Product{}).Count(&count)
	if saved.Name != "Changed" || saved.ID != p.ID || count != 2 {
		t.Fatalf("upsert failed: %+v count=%d", saved, count)
	}
}
