package handlers

import (
	"bytes"
	"easywms-demo-v3/internal/models"
	"easywms-demo-v3/internal/testdb"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestMasterValidation(t *testing.T) {
	db := testdb.Open(t)
	if err := db.AutoMigrate(&models.Warehouse{}, &models.Zone{}, &models.Unit{}, &models.ProductCategory{}, &models.StorageType{}, &models.ReasonCode{}, &models.Supplier{}, &models.Customer{}); err != nil {
		t.Fatal(err)
	}
	h := Handler{DB: db}
	r := gin.New()
	endpoints := map[string]gin.HandlerFunc{"products": h.CreateProduct, "warehouses": h.CreateWarehouse, "zones": h.CreateZone, "units": h.CreateUnit, "categories": h.CreateCategory, "storage-types": h.CreateStorageType, "reason-codes": h.CreateReasonCode, "suppliers": h.CreateSupplier, "customers": h.CreateCustomer}
	for name, handler := range endpoints {
		r.POST("/"+name, handler)
	}
	send := func(path, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest("POST", "/"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		out := httptest.NewRecorder()
		r.ServeHTTP(out, req)
		return out
	}
	for name := range endpoints {
		for _, body := range []string{`{}`, `{"sku":"  ","code":"  ","name":" \t ","warehouse_code":"  ","movement_type":" "}`} {
			if out := send(name, body); out.Code != 400 {
				t.Errorf("%s: expected 400, got %d %s", name, out.Code, out.Body.String())
			}
		}
	}
	for _, body := range []string{`{"sku":"P","name":"Product","min_stock":-1}`, `{"sku":"P","name":"Product","min_stock":"invalid"}`} {
		if out := send("products", body); out.Code != 400 {
			t.Fatal(out.Code, out.Body.String())
		}
	}
	if out := send("zones", `{"code":"Z","name":"Zone","warehouse_code":"missing"}`); out.Code != 400 {
		t.Fatal(out.Code, out.Body.String())
	}
	if out := send("reason-codes", `{"code":"R","name":"Reason","movement_type":"UNKNOWN"}`); out.Code != 400 {
		t.Fatal(out.Code, out.Body.String())
	}
	for path, body := range map[string]string{"warehouses": `{"code":" W ","name":" Warehouse "}`, "products": `{"sku":" P ","name":" Product ","min_stock":0}`} {
		if out := send(path, body); out.Code != 201 {
			t.Fatal(out.Code, out.Body.String())
		}
	}
	if out := send("zones", `{"code":" Z ","name":" Zone ","warehouse_code":" W "}`); out.Code != 201 {
		t.Fatal(out.Code, out.Body.String())
	}
	var p models.Product
	if err := db.First(&p, "sku=?", "P").Error; err != nil {
		t.Fatal(err)
	}
	if p.Name != "Product" || p.Unit != "PCS" {
		t.Fatalf("unexpected normalization: %+v", p)
	}
}

func employeeDeleteRouter(db *gorm.DB) *gin.Engine {
	r := gin.New()
	h := Handler{DB: db}
	r.DELETE("/:resource/:id", func(c *gin.Context) { c.Set("user_id", c.GetHeader("X-Test-Actor")) }, h.DeleteMaster)
	return r
}
func deleteAs(r *gin.Engine, target, actor models.Employee) *httptest.ResponseRecorder {
	req := httptest.NewRequest("DELETE", "/employees/"+target.ID.String(), nil)
	req.Header.Set("X-Test-Actor", actor.ID.String())
	out := httptest.NewRecorder()
	r.ServeHTTP(out, req)
	return out
}
func TestEmployeeDeletionGuards(t *testing.T) {
	db := testdb.Open(t)
	admin := models.Employee{Code: "A", Username: "custom-owner", Name: "Owner", Role: "ADMIN", Active: true}
	worker := models.Employee{Code: "W", Username: "worker", Name: "Worker", Role: "WAREHOUSE", Active: true}
	for _, row := range []*models.Employee{&admin, &worker} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	r := employeeDeleteRouter(db)
	if out := deleteAs(r, admin, admin); out.Code != 400 || !bytes.Contains(out.Body.Bytes(), []byte("own account")) {
		t.Fatal(out.Code, out.Body.String())
	}
	if err := protectLastAdmin(db, admin); err == nil {
		t.Fatal("last administrator not protected")
	}
	if out := deleteAs(r, admin, worker); out.Code != 403 {
		t.Fatal("non-admin deleted admin", out.Code)
	}
	if out := deleteAs(r, worker, admin); out.Code != 200 {
		t.Fatal(out.Code, out.Body.String())
	}
	var count int64
	db.Model(&models.Employee{}).Where("role=? AND active=?", "ADMIN", true).Count(&count)
	if count != 1 {
		t.Fatal("administrator lost")
	}
}

func TestConcurrentAdminDeletionsKeepAdministrator(t *testing.T) {
	db := testdb.Open(t)
	a := models.Employee{Code: "A", Username: "a", Name: "A", Role: "ADMIN", Active: true}
	b := models.Employee{Code: "B", Username: "b", Name: "B", Role: "ADMIN", Active: true}
	for _, row := range []*models.Employee{&a, &b} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	r := employeeDeleteRouter(db)
	var wg sync.WaitGroup
	results := make(chan int, 2)
	for _, pair := range [][2]models.Employee{{a, b}, {b, a}} {
		wg.Add(1)
		go func(target, actor models.Employee) { defer wg.Done(); results <- deleteAs(r, target, actor).Code }(pair[0], pair[1])
	}
	wg.Wait()
	close(results)
	success := 0
	for status := range results {
		if status == 200 {
			success++
		} else if status != 403 && status != 400 {
			t.Fatal("unexpected response", status)
		}
	}
	var count int64
	db.Model(&models.Employee{}).Where("role=? AND active=?", "ADMIN", true).Count(&count)
	if success != 1 || count != 1 {
		t.Fatalf("success=%d remaining=%d", success, count)
	}
}
