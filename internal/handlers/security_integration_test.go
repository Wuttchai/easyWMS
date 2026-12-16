package handlers

import (
	"bytes"
	"easywms-demo-v3/internal/auth"
	"easywms-demo-v3/internal/models"
	"easywms-demo-v3/internal/testdb"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"net/http/httptest"
	"sync"
	"testing"
)

func TestMutationReplayAndConflict(t *testing.T) {
	db := testdb.Open(t)
	p := models.Product{SKU: "P", Name: "Product"}
	l := models.Location{Code: "A"}
	db.Create(&p)
	db.Create(&l)
	router := gin.New()
	h := Handler{DB: db}
	router.POST("/api/receive", func(c *gin.Context) { c.Set("user_id", "tester"); c.Set("username", "tester") }, h.Mutation("receive"))
	key := uuid.NewString()
	body := `{"sku":"P","location_code":"A","qty":3}`
	send := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/api/receive", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", key)
		r := httptest.NewRecorder()
		router.ServeHTTP(r, req)
		return r
	}
	var wg sync.WaitGroup
	results := make(chan *httptest.ResponseRecorder, 5)
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); results <- send(body) }()
	}
	wg.Wait()
	close(results)
	for r := range results {
		if r.Code != 200 {
			t.Fatalf("status %d %s", r.Code, r.Body.String())
		}
	}
	var inv models.Inventory
	db.First(&inv)
	if inv.Qty != 3 {
		t.Fatal("duplicate stock", inv.Qty)
	}
	if r := send(`{"sku":"P","location_code":"A","qty":4}`); r.Code != 409 {
		t.Fatal("expected conflict", r.Code)
	}
}

func TestProductReceiveUnits(t *testing.T) {
	db := testdb.Open(t)
	p := models.Product{SKU: "A", Name: "A", Unit: "PCS"}
	for _, row := range []any{&p, &models.Unit{Code: "BOX", Name: "Box"}} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	router := gin.New()
	h := Handler{DB: db}
	router.PUT("/units/:id", h.SaveReceiveUnits)
	router.GET("/products", h.ListProducts)
	save := func(units string, expected int) {
		t.Helper()
		req := httptest.NewRequest("PUT", "/units/"+p.ID.String(), bytes.NewBufferString(`{"base_unit":"PCS","units":`+units+`}`))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != expected {
			t.Fatalf("got %d: %s", w.Code, w.Body.String())
		}
	}
	save(`[{"code":"BOX","factor":12}]`, 200)
	save(`[{"code":"BOX","factor":1},{"code":"BOX","factor":2}]`, 400)
	save(`[{"code":"UNKNOWN","factor":12}]`, 400)
	save(`[{"code":"PCS","factor":2}]`, 400)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("GET", "/products", nil))
	if w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte(`"factor":12`)) {
		t.Fatalf("expected original conversion: %s", w.Body.String())
	}
	save(`[]`, 200)
	var count int64
	if err := db.Model(&models.ProductReceiveUnit{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("expected no conversions: %d, %v", count, err)
	}
}

func TestReceiveMultipleItems(t *testing.T) {
	db := testdb.Open(t)
	for _, sku := range []string{"P1", "P2"} {
		if err := db.Create(&models.Product{SKU: sku, Name: sku}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Create(&models.Location{Code: "A"}).Error; err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	h := Handler{DB: db}
	router.POST("/api/receive", h.Mutation("receive"))
	send := func(key, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/api/receive", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", key)
		r := httptest.NewRecorder()
		router.ServeHTTP(r, req)
		return r
	}
	key := uuid.NewString()
	if r := send(key, `{"items":[{"sku":"P1","location_code":"A","qty":3},{"sku":"P2","location_code":"A","qty":5,"mfg_date":"2026-02-01T00:00:00Z","exp_date":"2026-01-01T00:00:00Z"}]}`); r.Code != 400 {
		t.Fatalf("expected invalid dates to reject receipt, got %d: %s", r.Code, r.Body.String())
	}
	var count int64
	if err := db.Model(&models.Inventory{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("inventory survived rollback: count=%d error=%v", count, err)
	}
	body := `{"items":[{"sku":"P1","location_code":"A","qty":3},{"sku":"P2","location_code":"A","qty":5,"lot_no":"L1"}]}`
	first := send(key, body)
	replay := send(key, body)
	if first.Code != 200 || replay.Code != 200 || replay.Body.String() != first.Body.String() {
		t.Fatalf("expected successful receipt and replay, got %d %s and %d %s", first.Code, first.Body, replay.Code, replay.Body)
	}
	var movements []models.StockMovement
	if err := db.Where("type = ?", "IN").Order("qty").Find(&movements).Error; err != nil {
		t.Fatal(err)
	}
	if len(movements) != 2 || movements[0].Qty != 3 || movements[1].Qty != 5 ||
		movements[0].ReceiptID == "" || movements[0].ReceiptID != movements[1].ReceiptID || movements[1].ReceiptLine != 2 ||
		movements[0].Reference == "" || movements[0].Reference != movements[1].Reference || movements[1].LotNo != "L1" {
		t.Fatalf("unexpected receive movements: %+v", movements)
	}
}

func TestAuthUsesCurrentAccount(t *testing.T) {
	db := testdb.Open(t)
	employee := models.Employee{Username: "user", Code: "U", Name: "User", Role: "WAREHOUSE", Active: true}
	db.Create(&employee)
	h := Handler{DB: db, JWTSecret: "test-secret"}
	token, _ := auth.Sign(h.JWTSecret, auth.Claims{UserID: employee.ID.String(), Username: employee.Username, Role: "ADMIN", Exp: auth.ExpiresIn(1)})
	router := gin.New()
	router.GET("/admin", h.Auth(), RequireRoles("ADMIN"), func(c *gin.Context) { c.Status(200) })
	call := func() int {
		req := httptest.NewRequest("GET", "/admin", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		r := httptest.NewRecorder()
		router.ServeHTTP(r, req)
		return r.Code
	}
	if call() != 403 {
		t.Fatal("stale role granted access")
	}
	db.Model(&employee).Update("active", false)
	if call() != 401 {
		t.Fatal("disabled account still authorized")
	}
}
