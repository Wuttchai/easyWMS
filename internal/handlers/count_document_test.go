package handlers

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"easywms-demo-v3/internal/database"
	"easywms-demo-v3/internal/models"
	"easywms-demo-v3/internal/testdb"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func TestCountDocumentMigrationAndReplay(t *testing.T) {
	t.Setenv("SEED_DEMO", "false")
	db := testdb.Open(t)
	p := models.Product{SKU: "A", Name: "A"}
	l := models.Location{Code: "L"}
	for _, row := range []any{&p, &l, &models.Product{SKU: "B", Name: "B"}} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	legacy := models.StockCount{DocumentNo: "OLD", ProductID: p.ID, LocationID: l.ID, Status: "COMPLETED"}
	if err := db.Create(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	// Recreate the previous index in the disposable test schema.
	for _, sql := range []string{
		"ALTER TABLE stock_counts DROP COLUMN line_no",
		"CREATE UNIQUE INDEX idx_stock_counts_document_no ON stock_counts(document_no)",
	} {
		if err := db.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := database.MigrateAndSeed(db); err != nil {
		t.Fatal(err)
	}
	h := Handler{DB: db}
	router := gin.New()
	router.POST("/count", func(c *gin.Context) { c.Set("username", "tester") }, h.Mutation("count"))
	router.GET("/history", h.ListStockCounts)
	key := uuid.NewString()
	body := `{"items":[{"sku":"A","location_code":"L","counted_qty":0},{"sku":"B","location_code":"L","counted_qty":3}]}`
	var first string
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest("POST", "/count", bytes.NewBufferString(body))
		req.Header.Set("Idempotency-Key", key)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != 200 || i == 1 && first != w.Body.String() {
			t.Fatalf("count %d: %s", w.Code, w.Body.String())
		}
		first = w.Body.String()
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("GET", "/history", nil))
	var rows []models.StockCount
	if err := json.Unmarshal(w.Body.Bytes(), &rows); err != nil || len(rows) != 3 {
		t.Fatalf("history: %s", w.Body.String())
	}
	if rows[2].DocumentNo != "OLD" || rows[2].LineNo != 1 || rows[0].DocumentNo != rows[1].DocumentNo || rows[1].LineNo != 2 || rows[1].Status != "PENDING_APPROVAL" || rows[0].Status != "COMPLETED" {
		t.Fatalf("unexpected history: %+v", rows)
	}
}
