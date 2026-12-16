package routes

import (
	"easywms-demo-v3/internal/auth"
	"easywms-demo-v3/internal/handlers"
	"easywms-demo-v3/internal/models"
	"easywms-demo-v3/internal/testdb"
	"encoding/json"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCommercialWorkflow(t *testing.T) {
	db := testdb.Open(t)
	p := models.Product{SKU: "P1", Name: "First", Barcode: "B1", Unit: "PCS"}
	a := models.Location{Code: "A"}
	admin := models.Employee{Username: "owner", Role: "ADMIN", PasswordHash: auth.HashPassword("old-value-testing"), Active: true}
	for _, m := range []any{&admin, &p, &a, &models.Location{Code: "B"}, &models.Product{SKU: "P2", Name: "Other", Unit: "PCS"}} {
		if err := db.Create(m).Error; err != nil {
			t.Fatal(err)
		}
	}
	r := gin.New()
	Register(r, handlers.Handler{DB: db, JWTSecret: "sample-secret"})
	token, _ := auth.Sign("sample-secret", auth.Claims{UserID: admin.ID.String(), Exp: auth.ExpiresIn(1)})
	send := func(method, url, body string, want int) string {
		t.Helper()
		req := httptest.NewRequest(method, url, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", uuid.NewString())
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s: %d %s", url, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	send("PUT", "/api/company", `{"name":"Customer","prefix":"WH"}`, 200)
	send("POST", "/api/products", `{"sku":"B1","name":"bad"}`, 400)
	send("POST", "/api/products", `{"sku":"P3","barcode":"B1","name":"bad"}`, 400)
	send("POST", "/api/products", `{"sku":"P3","barcode":"P2","name":"bad"}`, 400)
	receipt := send("POST", "/api/receive", `{"items":[{"sku":"P1","location_code":"A","qty":6,"lot_no":"LOT1","exp_date":"2028-01-01T00:00:00Z"},{"sku":"P2","location_code":"A","qty":2}]}`, 200)
	if !strings.Contains(receipt, "WH-RCV-") {
		t.Fatal(receipt)
	}
	send("PUT", "/api/products/"+p.ID.String(), `{"sku":"P1","name":"test","unit":"BOX"}`, 400)
	movements := func(kind string, n int) string {
		t.Helper()
		body := send("GET", "/api/movements?type="+kind+"&documents=1&q=First", "", 200)
		var rows []models.StockMovement
		if err := json.Unmarshal([]byte(body), &rows); err != nil || len(rows) != n || rows[0].DocumentID == "" {
			t.Fatalf("incomplete %s: %s", kind, body)
		}
		return rows[0].DocumentID
	}
	receiptID := movements("IN", 2)
	balance := func(want float64) {
		t.Helper()
		var inv models.Inventory
		if err := db.Where("location_id=? and product_id=?", a.ID, p.ID).First(&inv).Error; err != nil || inv.Qty != want {
			t.Fatalf("balance %v expected %v", inv.Qty, want)
		}
	}
	issue := `{"items":[{"sku":"P1","location_code":"A","lot_no":"LOT1","qty":2},{"sku":"P2","location_code":"A","qty":8}]}`
	send("POST", "/api/issue", issue, 400)
	balance(6)
	send("POST", "/api/issue", strings.Replace(issue, "qty\":8", "qty\":1", 1), 200)
	balance(4)
	issueID := movements("OUT", 2)
	reverse := func(id string, status int) {
		t.Helper()
		send("POST", "/api/documents/"+id+"/reverse", `{"reason":"correction"}`, status)
	}
	reverse(receiptID, 400)
	balance(4)
	reverse(issueID, 200)
	balance(6)
	reverse(issueID, 400)
	send("POST", "/api/transfer", `{"items":[{"sku":"P1","from_location":"A","to_location":"B","qty":3}]}`, 200)
	balance(3)
	reverse(movements("TRANSFER_OUT", 1), 200)
	balance(6)
	reverse(receiptID, 200)
	balance(0)
	card := send("GET", "/api/stock-card/"+p.ID.String(), "", 200)
	if !strings.Contains(card, "REV_OUT") || !strings.Contains(card, "balance") {
		t.Fatal(card)
	}
	send("PUT", "/api/password", `{"current":"old-value-testing","password":"new-value-testing"}`, 200)
	send("GET", "/api/audit", "", 401)
	var events []models.AuditEntry
	if err := db.Find(&events).Error; err != nil || len(events) != 8 {
		t.Fatalf("events: %d %v", len(events), err)
	}
	for _, ev := range events {
		if strings.Contains(ev.Details, "value-testing") {
			t.Fatal("password in audit log")
		}
	}
}
