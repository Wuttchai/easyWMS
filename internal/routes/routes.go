package routes

import (
	"easywms-demo-v3/internal/handlers"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

func Register(r *gin.Engine, h handlers.Handler) {
	r.Use(func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Referrer-Policy", "same-origin")
		if strings.HasPrefix(c.Request.URL.Path, "/api/") {
			c.Header("Cache-Control", "no-store")
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 6<<20)
		}
		c.Next()
	})
	// Revalidate UI assets so HTML and JavaScript stay in sync after updates.
	r.Use(func(c *gin.Context) {
		if c.Request.Method == http.MethodGet && !strings.HasPrefix(c.Request.URL.Path, "/api/") {
			c.Header("Cache-Control", "no-cache")
		}
		c.Next()
	})
	r.POST("/api/login", loginLimit(10, time.Minute), h.Login)
	r.GET("/healthz", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) })
	r.GET("/readyz", ready(h))

	api := r.Group("/api", h.Auth(), h.MenuAccess())
	{
		api.GET("/access", h.Access)
		api.GET("/system/status", handlers.RequireRoles("ADMIN"), h.SystemStatus)
		api.GET("/drafts/:kind", h.Drafts)
		api.POST("/drafts/:kind", h.Drafts)
		api.GET("/reports/overview", h.Overview)
		api.GET("/reports/insights", h.Insights)
		api.PUT("/standard-cost", handlers.RequireRoles("ADMIN"), h.Audited(handlers.Handler.SetCost))
		api.GET("/audit/:id/changes", handlers.RequireRoles("ADMIN"), h.AuditChanges)
		api.GET("/dashboard", h.Dashboard)
		api.GET("/alerts", h.Alerts)
		api.GET("/orders/:kind", h.Orders)
		api.POST("/orders/:kind", h.Mutation("order"))
		api.PUT("/master/:resource/:id", handlers.RequireRoles("ADMIN", "SUPERVISOR"), h.Audited(handlers.Handler.EditMaster))
		api.GET("/company", h.Company)
		api.PUT("/company", handlers.RequireRoles("ADMIN"), h.Audited(handlers.Handler.Company))
		api.PUT("/password", h.Audited(handlers.Handler.Password))
		api.PUT("/employees/:id/password", handlers.RequireRoles("ADMIN"), h.Audited(handlers.Handler.Password))
		api.GET("/stock-card/:id", h.StockCard)
		api.GET("/audit", handlers.RequireRoles("ADMIN"), h.Audit)
		api.PUT("/products/:id", handlers.RequireRoles("ADMIN", "SUPERVISOR"), h.Audited(handlers.Handler.EditProduct))
		api.GET("/products", h.ListProducts)
		api.PUT("/product-receive-units/:id", handlers.RequireRoles("ADMIN", "SUPERVISOR"), h.Audited(handlers.Handler.SaveReceiveUnits))
		api.POST("/products", handlers.RequireRoles("ADMIN", "SUPERVISOR"), h.Audited(handlers.Handler.CreateProduct))
		api.GET("/products/export", h.ExportProductsCSV)
		api.POST("/products/import", handlers.RequireRoles("ADMIN", "SUPERVISOR"), h.Audited(handlers.Handler.ImportProductsCSV))
		api.GET("/products/:sku/label", h.ProductLabel)
		api.GET("/products/:sku/barcode", h.ProductBarcode)
		api.GET("/warehouses", h.ListWarehouses)
		api.POST("/warehouses", handlers.RequireRoles("ADMIN"), h.Audited(handlers.Handler.CreateWarehouse))
		api.GET("/zones", h.ListZones)
		api.POST("/zones", handlers.RequireRoles("ADMIN"), h.Audited(handlers.Handler.CreateZone))
		api.GET("/locations", h.ListLocations)
		api.POST("/locations", handlers.RequireRoles("ADMIN"), h.Audited(handlers.Handler.CreateLocation))
		api.DELETE("/:resource/:id", handlers.RequireRoles("ADMIN"), h.Audited(handlers.Handler.DeleteMaster))
		api.GET("/units", h.ListUnits)
		api.POST("/units", handlers.RequireRoles("ADMIN"), h.Audited(handlers.Handler.CreateUnit))
		api.GET("/suppliers", h.ListSuppliers)
		api.POST("/suppliers", handlers.RequireRoles("ADMIN", "SUPERVISOR"), h.Audited(handlers.Handler.CreateSupplier))
		api.GET("/customers", h.ListCustomers)
		api.POST("/customers", handlers.RequireRoles("ADMIN", "SUPERVISOR"), h.Audited(handlers.Handler.CreateCustomer))
		api.GET("/employees", handlers.RequireRoles("ADMIN"), h.ListEmployees)
		api.POST("/employees", handlers.RequireRoles("ADMIN"), h.Audited(handlers.Handler.CreateEmployee))
		api.GET("/categories", h.ListCategories)
		api.POST("/categories", handlers.RequireRoles("ADMIN"), h.Audited(handlers.Handler.CreateCategory))
		api.GET("/storage-types", h.ListStorageTypes)
		api.POST("/storage-types", handlers.RequireRoles("ADMIN"), h.Audited(handlers.Handler.CreateStorageType))
		api.GET("/reason-codes", h.ListReasonCodes)
		api.POST("/reason-codes", handlers.RequireRoles("ADMIN"), h.Audited(handlers.Handler.CreateReasonCode))
		api.GET("/inventory", h.ListInventory)
		api.GET("/inventory/export", h.ExportInventoryExcel)
		api.GET("/inventory-lots", h.ListLotInventory)
		api.GET("/movements", h.ListMovements)
		api.GET("/movements/export", h.ExportMovementsExcel)
		api.GET("/stock-counts", h.ListStockCounts)
		api.GET("/adjustments", h.ListAdjustments)
		api.POST("/receive", h.Mutation("receive"))
		api.POST("/issue", h.Mutation("issue"))
		api.POST("/documents/:id/reverse", handlers.RequireRoles("ADMIN", "SUPERVISOR"), h.Mutation("reverse"))
		api.POST("/transfer", h.Mutation("transfer"))
		api.POST("/stock-count", h.Mutation("count"))
		api.POST("/adjustments", h.Mutation("adjustment"))
		api.POST("/adjustments/:id/approve", handlers.RequireRoles("ADMIN", "SUPERVISOR"), h.Mutation("approve"))
		api.POST("/adjustments/:id/reject", handlers.RequireRoles("ADMIN", "SUPERVISOR"), h.Mutation("reject"))
	}

	r.StaticFile("/", "./web/index.html")
	r.StaticFile("/index.html", "./web/index.html")
	r.StaticFile("/app.js", "./web/app.js")
	r.StaticFile("/styles.css", "./web/styles.css")
	r.StaticFile("/js/core.js", "./web/js/core.js")
	r.StaticFile("/js/inventory.js", "./web/js/inventory.js")
	r.StaticFile("/js/master.js", "./web/js/master.js")
	r.StaticFile("/js/commercial.js", "./web/js/commercial.js")
	r.StaticFile("/js/business.js", "./web/js/business.js")
	r.StaticFile("/js/documents.js", "./web/js/documents.js")
	r.StaticFile("/js/workspace.js", "./web/js/workspace.js")
	r.StaticFile("/js/orders.js", "./web/js/orders.js")
	r.StaticFile("/js/insights.js", "./web/js/insights.js")
	r.StaticFile("/js/guide.js", "./web/js/guide.js")
	r.StaticFile("/js/transactions.js", "./web/js/transactions.js")
	r.StaticFile("/js/scanner.js", "./web/js/scanner.js")
	r.NoRoute(func(c *gin.Context) {
		if c.Request.URL.Path == "/api" || strings.HasPrefix(c.Request.URL.Path, "/api/") {
			c.JSON(http.StatusNotFound, gin.H{"error": "API endpoint not found"})
			return
		}
		if c.Request.Method == http.MethodGet {
			c.File("./web/index.html")
			return
		}
		c.JSON(404, gin.H{"error": "not found"})
	})
}
