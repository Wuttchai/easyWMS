package routes

import (
	"easywms-demo-v3/internal/handlers"
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	"testing"
	"time"
)

func TestLoginRateLimit(t *testing.T) {
	r := gin.New()
	r.SetTrustedProxies(nil)
	r.POST("/login", loginLimit(2, time.Minute), func(c *gin.Context) { c.Status(401) })
	for i, want := range []int{401, 401, 429} {
		req := httptest.NewRequest("POST", "/login", nil)
		req.RemoteAddr = "192.0.2.1:1234"
		req.Header.Set("X-Forwarded-For", "198.51.100."+string(rune('1'+i)))
		result := httptest.NewRecorder()
		r.ServeHTTP(result, req)
		if result.Code != want {
			t.Fatalf("attempt %d: got %d want %d", i, result.Code, want)
		}
		if want == 429 && result.Header().Get("Retry-After") == "" {
			t.Fatal("missing retry header")
		}
	}
	req := httptest.NewRequest("POST", "/login", nil)
	req.RemoteAddr = "192.0.2.2:1234"
	result := httptest.NewRecorder()
	r.ServeHTTP(result, req)
	if result.Code != 401 {
		t.Fatal("unrelated IP blocked")
	}
}

func TestHealthAndReadiness(t *testing.T) {
	r := gin.New()
	Register(r, handlers.Handler{})
	for path, want := range map[string]int{"/healthz": 200, "/readyz": 503} {
		result := httptest.NewRecorder()
		r.ServeHTTP(result, httptest.NewRequest("GET", path, nil))
		if result.Code != want {
			t.Fatalf("%s: %d", path, result.Code)
		}
	}
}
