package handlers

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"easywms-demo-v3/internal/models"
	"easywms-demo-v3/internal/testdb"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func TestDocumentHistorySearchAndWorkbook(t *testing.T) {
	db := testdb.Open(t)
	p := models.Product{SKU: "SKU-A", Name: "First"}
	l := models.Location{Code: "A"}
	for _, v := range []any{&p, &l} {
		if err := db.Create(v).Error; err != nil {
			t.Fatal(err)
		}
	}
	// At midnight in Bangkok. One matching lot should bring back both lines.
	day := time.Date(2026, 12, 16, 17, 0, 0, 0, time.UTC)
	for i, lot := range []string{"FIRST", "SECOND", "OLD"} {
		stamp := day
		if i == 2 {
			stamp = stamp.Add(-time.Second)
		}
		x := models.StockMovement{ID: uuid.New(), ProductID: p.ID, LocationID: l.ID, LotNo: lot, Type: "OUT", Reference: "legacy", CreatedAt: stamp, Qty: 1}
		if err := db.Create(&x).Error; err != nil {
			t.Fatal(err)
		}
	}
	get := func(extra string) []byte {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "/api/movements?type=OUT&documents=1&from=2026-12-17&to=2026-12-17"+extra, nil)
		Handler{DB: db}.ListMovements(c)
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
		return w.Body.Bytes()
	}
	var lines []models.StockMovement
	if err := json.Unmarshal(get("&q=FIRST"), &lines); err != nil || len(lines) != 2 || lines[0].HistoryKey == "" || lines[0].HistoryKey != lines[1].HistoryKey {
		t.Fatalf("invalid grouped result: %+v %v", lines, err)
	}
	data := get("&export=xlsx")
	book, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	sheet, err := book.Open("xl/worksheets/sheet1.xml")
	if err != nil {
		t.Fatal(err)
	}
	defer sheet.Close()
	content, err := io.ReadAll(sheet)
	if err != nil || !strings.Contains(string(content), "SECOND") || strings.Contains(string(content), "OLD") {
		t.Fatal("incorrect workbook dates", err)
	}
}
