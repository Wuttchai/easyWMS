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
	"time"
)

func TestBusinessReportsAndMenus(t *testing.T) {
	t.Setenv("SEED_DEMO", "false")
	db := testdb.Open(t)
	if err := database.MigrateAndSeed(db); err != nil {
		t.Fatal(err)
	}
	admin := models.Employee{Username: "admin-test", Code: "A", Role: "ADMIN", Active: true}
	staff := models.Employee{Username: "staff", Code: "S", Role: "WAREHOUSE", Name: "Before", PasswordHash: "never-log-this", Active: true}
	p := models.Product{SKU: "AAA", Name: "Item", Unit: "PCS"}
	l := models.Location{Code: "L"}
	for _, v := range []any{&admin, &staff, &p, &l} {
		if err := db.Create(v).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Create(&models.Inventory{ProductID: p.ID, LocationID: l.ID, Qty: 15}).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, v := range []struct {
		kind string
		days int
		qty  float64
		rev  string
	}{
		{"IN", 120, 10, ""}, {"IN", 85, 5, ""}, {"OUT", 65, 5, ""}, {"IN", 5, 5, ""}, {"OUT", 1, 3, "REV-1"}, {"TRANSFER_IN", 0, 4, ""},
	} {
		if err := db.Create(&models.StockMovement{ID: uuid.New(), ProductID: p.ID, LocationID: l.ID, Type: v.kind, Qty: v.qty, CreatedAt: now.AddDate(0, 0, -v.days), ReversedBy: v.rev}).Error; err != nil {
			t.Fatal(err)
		}
	}
	r := gin.New()
	Register(r, handlers.Handler{DB: db, JWTSecret: "test"})
	send := func(account models.Employee, method, url, body string, want int) string {
		t.Helper()
		token, _ := auth.Sign("test", auth.Claims{UserID: account.ID.String(), Exp: auth.ExpiresIn(1), Version: account.SessionVersion})
		req := httptest.NewRequest(method, url, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s: %d %s", url, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	send(staff, "GET", "/api/reports/overview", "", 403)
	send(admin, "PUT", "/api/master/employees/"+staff.ID.String(), `{"name":"After","role":"WAREHOUSE","active":true,"menus":["reports"]}`, 200)
	send(staff, "GET", "/api/access", "", 401)
	staff.SessionVersion++
	send(staff, "GET", "/api/inventory", "", 403)
	send(staff, "POST", "/api/issue", "{}", 403)
	send(staff, "GET", "/api/audit/1/changes", "", 403)
	body := send(staff, "GET", "/api/reports/overview", "", 200)
	var report struct {
		Rows []struct{ Qty, D30, D90, Older, Unknown, Idle, Issues float64 }
	}
	if err := json.Unmarshal([]byte(body), &report); err != nil || len(report.Rows) != 1 {
		t.Fatal(body, err)
	}
	row := report.Rows[0]
	if row.D30 != 5 || row.D90 != 5 || row.Older != 5 || row.Unknown != 0 || row.Idle != 65 || row.Issues != 0 || row.Qty != 15 {
		t.Fatal(body)
	}
	changes := send(admin, "GET", "/api/audit/1/changes", "", 200)
	if !strings.Contains(changes, "Before") || !strings.Contains(changes, "After") || strings.Contains(changes, "never-log-this") {
		t.Fatal(changes)
	}
	send(admin, "PUT", "/api/master/employees/"+staff.ID.String(), `{"name":"No","role":"WAREHOUSE","active":true,"menus":["bogus"]}`, 400)
}
