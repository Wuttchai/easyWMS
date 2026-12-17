package routes

import (
	"easywms-demo-v3/internal/auth"
	"easywms-demo-v3/internal/database"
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

func TestWarehouseWorkspace(t *testing.T) {
	t.Setenv("SEED_DEMO", "false")
	db := testdb.Open(t)
	if err := database.MigrateAndSeed(db); err != nil {
		t.Fatal(err)
	}
	admin := models.Employee{Username: "boss", Code: "B", Role: "ADMIN", Active: true}
	staff := models.Employee{Username: "staff", Code: "S", Role: "WAREHOUSE", Active: true, WriteWarehouses: []string{"ONE"}}
	for _, v := range []any{&admin, &staff, &models.Product{SKU: "SKU", Name: "test", Unit: "PCS"}, &models.Location{Code: "A", WarehouseCode: "ONE"}, &models.Location{Code: "B", WarehouseCode: "TWO"}, &models.Customer{Code: "C"}, &models.Supplier{Code: "S"}} {
		if err := db.Create(v).Error; err != nil {
			t.Fatal(err)
		}
	}
	router := gin.New()
	Register(router, handlers.Handler{DB: db, JWTSecret: "test"})
	call := func(u models.Employee, path, body string, status int, draft ...string) string {
		t.Helper()
		token, _ := auth.Sign("test", auth.Claims{UserID: u.ID.String(), Exp: auth.ExpiresIn(1)})
		method := "POST"
		if body == "" {
			method = "GET"
		}
		req := httptest.NewRequest(method, "/api/"+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", uuid.NewString())
		if len(draft) > 0 {
			req.Header.Set("X-Draft-ID", draft[0])
			req.Header.Set("X-Draft-Revision", "1")
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	getID := func(body string) string {
		var r struct{ ID string }
		if json.Unmarshal([]byte(body), &r) != nil || r.ID == "" {
			t.Fatal(body)
		}
		return r.ID
	}
	draft := `{"title":"test","payload":"{\"fields\":{},\"lines\":[]}","revision":1}`
	path := "drafts/receive?id=" + getID(call(staff, "drafts/receive", draft, 200))
	if call(admin, path, "", 200) != "[]" {
		t.Fatal("draft exposed")
	}
	call(admin, path, draft, 409)
	call(staff, path, draft, 200)
	call(staff, path, draft, 409)
	call(staff, path, `{"remove":true,"revision":2}`, 200)
	call(staff, "alerts", "", 200)
	call(admin, "system/status", "", 200)
	call(staff, "system/status", "", 403)
	call(staff, "inventory-lots", "", 200)
	call(staff, "reports/insights", "", 403)
	draftID := getID(call(staff, "drafts/receive", draft, 200))
	call(staff, "receive", `{"items":[{"sku":"SKU","location_code":"B","qty":5}]}`, 403, draftID)
	call(staff, "receive", `{"items":[{"sku":"SKU","location_code":"A","qty":5}]}`, 200, draftID)
	call(staff, "receive", `{"items":[{"sku":"SKU","location_code":"A","qty":5}]}`, 409, draftID)
	call(staff, "transfer", `{"sku":"SKU","from_location":"A","to_location":"B","qty":1}`, 403)
	id := getID(call(staff, "orders/SO", `{"action":"create","reference":"SO1","sku":"SKU","location":"A","party":"C","qty":4}`, 200))
	call(staff, "issue", `{"items":[{"sku":"SKU","location_code":"A","qty":2}]}`, 409)
	call(staff, "orders/SO", `{"id":"`+id+`","status":"RESERVED","action":"pick"}`, 200)
	call(staff, "orders/SO", `{"id":"`+id+`","status":"PICKED","action":"pack"}`, 200)
	call(staff, "orders/SO", `{"id":"`+id+`","status":"PACKED","action":"post","qty":4,"tracking":"TR1"}`, 200)
	var inv []models.Inventory
	if db.Find(&inv).Error != nil || len(inv) != 1 || inv[0].Qty != 1 {
		t.Fatalf("bad stock %+v", inv)
	}
	id = getID(call(staff, "orders/PO", `{"action":"create","reference":"PO1","sku":"SKU","location":"A","party":"S","qty":4}`, 200))
	call(staff, "orders/PO", `{"id":"`+id+`","status":"OPEN","action":"post","qty":2}`, 200)
	call(staff, "orders/PO", `{"id":"`+id+`","status":"OPEN","action":"post","done":2,"qty":3}`, 400)
	call(staff, "orders/PO", `{"id":"`+id+`","status":"OPEN","action":"post","done":2,"qty":2}`, 200)
	id = getID(call(staff, "orders/QC", `{"action":"create","reference":"QC1","sku":"SKU","location":"A","party":"hold","qty":5}`, 200))
	call(staff, "issue", `{"items":[{"sku":"SKU","location_code":"A","qty":1}]}`, 409)
	call(staff, "orders/QC", `{"id":"`+id+`","status":"HOLD","action":"release"}`, 400)
	call(admin, "orders/QC", `{"id":"`+id+`","status":"HOLD","action":"release"}`, 200)
	token, _ := auth.Sign("test", auth.Claims{UserID: admin.ID.String(), Exp: auth.ExpiresIn(1)})
	req := httptest.NewRequest("PUT", "/api/standard-cost", strings.NewReader(`{"sku":"SKU","satang":125}`))
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != 200 || !strings.Contains(call(admin, "reports/insights", "", 200), `"amount":"6.25"`) {
		t.Fatal(w.Body.String())
	}
	if err := db.Create(&models.Product{SKU: "TRACK", Name: "Serial", SerialTracked: true}).Error; err != nil {
		t.Fatal(err)
	}
	call(staff, "receive", `{"items":[{"sku":"TRACK","location_code":"A","qty":1}]}`, 409)
	call(staff, "receive", `{"items":[{"sku":"TRACK","location_code":"A","lot_no":"S1","qty":1}]}`, 200)
	call(admin, "receive", `{"items":[{"sku":"TRACK","location_code":"B","lot_no":"S1","qty":1}]}`, 409)
	if !strings.Contains(call(staff, "inventory-lots", "", 200), "received_at") {
		t.Fatal("missing FIFO date")
	}
	for _, kind := range []string{"CUSTOMER_RETURN", "SUPPLIER_RETURN"} {
		party := "C"
		if kind == "SUPPLIER_RETURN" {
			party = "S"
		}
		id = getID(call(staff, "orders/"+kind, `{"action":"create","reference":"`+kind+`","sku":"SKU","location":"A","party":"`+party+`","qty":1}`, 200))
		call(staff, "orders/"+kind, `{"id":"`+id+`","status":"OPEN","action":"post","qty":1}`, 200)
	}
}
