package handlers

import (
	"easywms-demo-v3/internal/models"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"slices"
	"strings"
)

var MenuNames = []string{"dashboard", "reports", "master", "inventory", "lots", "receive", "issue", "transfer", "stockcount", "adjustment", "movements"}

func validMenus(keys []string) bool {
	if len(keys) == 0 {
		return false
	}
	seen := map[string]bool{}
	for _, key := range keys {
		if !slices.Contains(MenuNames, key) || seen[key] {
			return false
		}
		seen[key] = true
	}
	return true
}
func allowedMenus(account models.Employee) []string {
	if account.Role == "ADMIN" {
		return MenuNames
	}
	if account.Menus != nil {
		return account.Menus
	}
	if account.Role == "SUPERVISOR" {
		return MenuNames
	}
	return []string{"dashboard", "master", "inventory", "lots", "receive", "issue", "transfer", "stockcount", "adjustment", "movements"}
}

func (h Handler) Access(c *gin.Context) {
	c.JSON(200, gin.H{"menus": c.MustGet("menus"), "role": c.GetString("role")})
}

// A transaction screen may read its dropdown sources, but cannot export or
// mutate the corresponding master data unless its own permissions allow it.
func (h Handler) MenuAccess() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetString("role") == "ADMIN" {
			c.Next()
			return
		}
		menus := c.MustGet("menus").([]string)
		has := func(keys ...string) bool {
			for _, key := range keys {
				if slices.Contains(menus, key) {
					return true
				}
			}
			return false
		}
		path := strings.TrimPrefix(c.FullPath(), "/api/")
		read := c.Request.Method == "GET"
		ok := false
		switch path {
		case "orders/:kind":
			ok = has(orderMenu(c.Param("kind")))
		case "drafts/:kind":
			ok = has(draftMenu(c.Param("kind")))
		case "access", "password":
			ok = true
		case "company":
			ok = read
		case "dashboard", "alerts":
			ok = has("dashboard")
		case "reports/overview", "reports/insights":
			ok = has("reports")
		case "inventory":
			ok = has("inventory", "transfer", "issue", "stockcount")
		case "inventory/export":
			ok = has("inventory")
		case "inventory-lots":
			ok = has("lots", "issue", "stockcount", "transfer")
		case "products":
			ok = has("master") || read && has("receive", "adjustment", "stockcount", "movements", "inventory")
		case "locations":
			ok = has("master") || read && has("transfer", "receive", "stockcount", "adjustment")
		case "suppliers":
			ok = has("master") || read && has("receive")
		case "customers":
			ok = has("master") || read && has("issue")
		case "receive", "issue", "transfer":
			ok = has(path)
		case "stock-count", "stock-counts":
			ok = has("stockcount")
		case "adjustments", "adjustments/:id/approve", "adjustments/:id/reject":
			ok = has("adjustment")
		case "movements/export", "stock-card/:id":
			ok = has("movements")
		case "movements":
			ok = has("movements")
			switch c.Query("type") {
			case "IN":
				ok = ok || has("receive")
			case "OUT":
				ok = ok || has("issue")
			case "TRANSFER_OUT":
				ok = ok || has("transfer")
			}
		case "documents/:id/reverse":
			if id, err := uuid.Parse(c.Param("id")); err == nil {
				var m models.StockMovement
				if h.DB.Select("type").Where("document_id=?", id.String()).First(&m).Error == nil {
					switch m.Type {
					case "IN":
						ok = has("receive")
					case "OUT":
						ok = has("issue")
					case "TRANSFER_IN", "TRANSFER_OUT":
						ok = has("transfer")
					}
				}
			}
		case "warehouses", "zones", "units", "categories", "storage-types", "reason-codes", "products/export", "products/import", "products/:sku/label", "products/:sku/barcode", "products/:id", "product-receive-units/:id", "master/:resource/:id":
			ok = has("master")
		}
		if !ok {
			c.AbortWithStatusJSON(403, gin.H{"error": "ไม่มีสิทธิ์ใช้งานเมนูนี้"})
			return
		}
		c.Next()
	}
}
