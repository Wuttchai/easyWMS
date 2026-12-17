package handlers

import (
	"encoding/csv"
	"errors"
	"fmt"
	"os"

	"strconv"
	"strings"
	"time"

	"easywms-demo-v3/internal/auth"
	"easywms-demo-v3/internal/models"
	"easywms-demo-v3/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Handler struct {
	DB        *gorm.DB
	JWTSecret string
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (h Handler) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	var u models.Employee
	if err := h.DB.Where("username=? AND active=?", req.Username, true).First(&u).Error; err != nil || !auth.VerifyPassword(u.PasswordHash, req.Password) {
		c.JSON(401, gin.H{"error": "invalid username or password"})
		return
	}
	if !strings.HasPrefix(u.PasswordHash, "$2") {
		if err := h.DB.Model(&u).Where("password_hash=?", u.PasswordHash).Update("password_hash", auth.HashPassword(req.Password)).Error; err != nil {
			c.JSON(500, gin.H{"error": "unable to upgrade password"})
			return
		}
	}
	if os.Getenv("APP_ENV") == "production" && demoPassword(req.Password) {
		c.JSON(401, gin.H{"error": "password reset required"})
		return
	}
	token, _ := auth.Sign(h.JWTSecret, auth.Claims{UserID: u.ID.String(), Username: u.Username, Role: u.Role, Version: u.SessionVersion, Exp: auth.ExpiresIn(12)})
	c.JSON(200, gin.H{"token": token, "user": gin.H{"id": u.ID, "name": u.Name, "username": u.Username, "role": u.Role}})
}
func (h Handler) Auth() gin.HandlerFunc {
	return func(c *gin.Context) {
		token := auth.Bearer(c.GetHeader("Authorization"))
		cl, err := auth.Parse(h.JWTSecret, token)
		if err != nil {
			c.AbortWithStatusJSON(401, gin.H{"error": "unauthorized"})
			return
		}
		var account models.Employee
		if err := h.DB.Where("id = ? AND active = ?", cl.UserID, true).First(&account).Error; err != nil || account.SessionVersion != cl.Version {
			c.AbortWithStatusJSON(401, gin.H{"error": "unauthorized"})
			return
		}
		c.Set("username", account.Username)
		c.Set("role", account.Role)
		c.Set("menus", allowedMenus(account))
		if account.Role != "ADMIN" && len(account.WriteWarehouses) > 0 {
			c.Set("write_warehouses", account.WriteWarehouses)
		}
		c.Set("user_id", cl.UserID)
		c.Next()
	}
}
func RequireRoles(roles ...string) gin.HandlerFunc {
	set := map[string]bool{}
	for _, r := range roles {
		set[r] = true
	}
	return func(c *gin.Context) {
		role, _ := c.Get("role")
		if !set[fmt.Sprint(role)] {
			c.AbortWithStatusJSON(403, gin.H{"error": "permission denied"})
			return
		}
		c.Next()
	}
}
func user(c *gin.Context) string { v, _ := c.Get("username"); return fmt.Sprint(v) }

func (h Handler) Dashboard(c *gin.Context) {
	var products, locations, warehouses, employees, pending int64
	var movements []models.StockMovement
	h.DB.Model(&models.Product{}).Count(&products)
	h.DB.Model(&models.Location{}).Count(&locations)
	h.DB.Model(&models.Warehouse{}).Count(&warehouses)
	h.DB.Model(&models.Employee{}).Where("active=?", true).Count(&employees)
	var pendingDocs int64
	h.DB.Model(&models.Adjustment{}).Where("status=?", "PENDING").Distinct("document_no").Count(&pendingDocs)
	h.DB.Model(&models.Adjustment{}).Where("status=?", "PENDING").Count(&pending)
	h.DB.Preload("Product").Preload("Location").Order("created_at desc").Limit(8).Find(&movements)
	var stats struct {
		Total float64
		Low   int64
	}
	if err := h.DB.Raw(`SELECT COALESCE(SUM(qty),0) AS total,
		COUNT(*) FILTER (WHERE COALESCE(qty,0)<=min_stock) AS low
		FROM products LEFT JOIN (SELECT product_id,SUM(qty) AS qty FROM inventories GROUP BY product_id) AS balances
		ON products.id=balances.product_id`).Scan(&stats).Error; err != nil {
		c.JSON(500, gin.H{"error": "unable to load stock summary"})
		return
	}
	c.JSON(200, gin.H{"products": products, "locations": locations, "warehouses": warehouses, "employees": employees, "total_qty": stats.Total, "low_stock": stats.Low, "pending_documents": pendingDocs, "pending_adjustments": pending, "recent_movements": movements})
}

func (h Handler) bindCreate(c *gin.Context, v any) bool {
	if err := c.ShouldBindJSON(v); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return false
	}
	return true
}
func (h Handler) create(c *gin.Context, v any) {
	if err := h.validateMaster(v); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	if err := h.DB.Create(v).Error; err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.JSON(201, v)
}
func (h Handler) ListProducts(c *gin.Context) {
	var r []models.Product
	if err := h.DB.Preload("ReceiveUnits", func(db *gorm.DB) *gorm.DB { return db.Order("unit_code") }).Order("sku").Find(&r).Error; err != nil {
		c.JSON(500, gin.H{"error": "unable to load products"})
		return
	}
	c.JSON(200, r)
}
func (h Handler) CreateProduct(c *gin.Context) {
	var r models.Product
	if !h.bindCreate(c, &r) {
		return
	}
	r.ReceiveUnits = nil
	if r.Unit == "" {
		r.Unit = "PCS"
	}
	h.saveProduct(c, &r, false)
}
func (h Handler) ListWarehouses(c *gin.Context) {
	var r []models.Warehouse
	h.DB.Order("code").Find(&r)
	c.JSON(200, r)
}
func (h Handler) CreateWarehouse(c *gin.Context) {
	var r models.Warehouse
	if h.bindCreate(c, &r) {
		h.create(c, &r)
	}
}
func (h Handler) ListZones(c *gin.Context) {
	var r []models.Zone
	h.DB.Order("code").Find(&r)
	c.JSON(200, r)
}
func (h Handler) CreateZone(c *gin.Context) {
	var r models.Zone
	if h.bindCreate(c, &r) {
		h.create(c, &r)
	}
}
func (h Handler) ListLocations(c *gin.Context) {
	var r []models.Location
	h.DB.Order("code").Find(&r)
	c.JSON(200, r)
}
func (h Handler) CreateLocation(c *gin.Context) {
	var r models.Location
	if h.bindCreate(c, &r) {
		r.WarehouseCode = strings.TrimSpace(r.WarehouseCode)
		r.ZoneCode = strings.TrimSpace(r.ZoneCode)
		r.Code = strings.TrimSpace(r.Code)
		r.Name = strings.TrimSpace(r.Name)
		if r.WarehouseCode == "" || r.ZoneCode == "" || r.Code == "" || r.Name == "" {
			c.JSON(400, gin.H{"error": "warehouse, zone, code and name are required"})
			return
		}
		var warehouse models.Warehouse
		if err := h.DB.Where("code = ?", r.WarehouseCode).First(&warehouse).Error; err != nil {
			c.JSON(400, gin.H{"error": "warehouse not found"})
			return
		}
		var zone models.Zone
		if err := h.DB.Where("code = ? AND warehouse_code = ?", r.ZoneCode, r.WarehouseCode).First(&zone).Error; err != nil {
			c.JSON(400, gin.H{"error": "zone does not belong to the selected warehouse"})
			return
		}
		h.create(c, &r)
	}
}
func (h Handler) DeleteLocation(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(400, gin.H{"error": "invalid location id"})
		return
	}
	var location models.Location
	if err := h.DB.First(&location, "id = ?", id).Error; err != nil {
		c.JSON(404, gin.H{"error": "location not found"})
		return
	}
	var qty float64
	h.DB.Model(&models.Inventory{}).Where("location_id = ?", id).Select("COALESCE(SUM(qty), 0)").Scan(&qty)
	if qty > 0 {
		c.JSON(400, gin.H{"error": "cannot delete a location with stock"})
		return
	}
	if err := h.DB.Delete(&location).Error; err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"message": "location deleted"})
}
func (h Handler) DeleteMaster(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(400, gin.H{"error": "invalid master id"})
		return
	}
	resource := c.Param("resource")
	var code string
	var record any
	switch resource {
	case "products":
		var row models.Product
		record, code = &row, "product"
		if err = h.DB.First(&row, "id = ?", id).Error; err == nil {
			var count int64
			h.DB.Model(&models.Inventory{}).Where("product_id = ?", id).Count(&count)
			if count == 0 {
				h.DB.Model(&models.InventoryLot{}).Where("product_id = ?", id).Count(&count)
			}
			if count == 0 {
				h.DB.Model(&models.StockMovement{}).Where("product_id = ?", id).Count(&count)
			}
			if count == 0 {
				h.DB.Model(&models.StockCount{}).Where("product_id = ?", id).Count(&count)
			}
			if count == 0 {
				h.DB.Model(&models.Adjustment{}).Where("product_id = ?", id).Count(&count)
			}
			if count > 0 {
				c.JSON(400, gin.H{"error": "cannot delete product because it is already used"})
				return
			}
		}
	case "warehouses":
		var row models.Warehouse
		record, code = &row, "warehouse"
		if err = h.DB.First(&row, "id = ?", id).Error; err == nil {
			var count int64
			h.DB.Model(&models.Zone{}).Where("warehouse_code = ?", row.Code).Count(&count)
			if count == 0 {
				h.DB.Model(&models.Location{}).Where("warehouse_code = ?", row.Code).Count(&count)
			}
			if count > 0 {
				c.JSON(400, gin.H{"error": "cannot delete warehouse because it has zones or locations"})
				return
			}
		}
	case "zones":
		var row models.Zone
		record, code = &row, "zone"
		if err = h.DB.First(&row, "id = ?", id).Error; err == nil {
			var count int64
			h.DB.Model(&models.Location{}).Where("zone_code = ? AND warehouse_code = ?", row.Code, row.WarehouseCode).Count(&count)
			if count > 0 {
				c.JSON(400, gin.H{"error": "cannot delete zone because it has locations"})
				return
			}
		}
	case "locations":
		var row models.Location
		record, code = &row, "location"
		if err = h.DB.First(&row, "id = ?", id).Error; err == nil {
			var count int64
			h.DB.Model(&models.Inventory{}).Where("location_id = ?", id).Count(&count)
			if count == 0 {
				h.DB.Model(&models.InventoryLot{}).Where("location_id = ?", id).Count(&count)
			}
			if count == 0 {
				h.DB.Model(&models.StockMovement{}).Where("location_id = ?", id).Count(&count)
			}
			if count == 0 {
				h.DB.Model(&models.StockCount{}).Where("location_id = ?", id).Count(&count)
			}
			if count == 0 {
				h.DB.Model(&models.Adjustment{}).Where("location_id = ?", id).Count(&count)
			}
			if count > 0 {
				c.JSON(400, gin.H{"error": "cannot delete location because it is already used"})
				return
			}
		}
	case "units":
		var row models.Unit
		record, code = &row, "unit"
		if err = h.DB.First(&row, "id = ?", id).Error; err == nil {
			var count int64
			h.DB.Model(&models.Product{}).Where("unit = ?", row.Code).Count(&count)
			if count == 0 {
				h.DB.Model(&models.ProductReceiveUnit{}).Where("unit_code = ?", row.Code).Count(&count)
			}
			if count > 0 {
				c.JSON(400, gin.H{"error": "cannot delete unit because it is used by products"})
				return
			}
		}
	case "categories":
		var row models.ProductCategory
		record, code = &row, "category"
		if err = h.DB.First(&row, "id = ?", id).Error; err == nil {
			var count int64
			h.DB.Model(&models.Product{}).Where("category_code = ?", row.Code).Count(&count)
			if count > 0 {
				c.JSON(400, gin.H{"error": "cannot delete category because it is used by products"})
				return
			}
		}
	case "storage-types":
		var row models.StorageType
		record, code = &row, "storage type"
		if err = h.DB.First(&row, "id = ?", id).Error; err == nil {
			var count int64
			h.DB.Model(&models.Product{}).Where("storage_type = ?", row.Code).Count(&count)
			if count > 0 {
				c.JSON(400, gin.H{"error": "cannot delete storage type because it is used by products"})
				return
			}
		}
	case "reason-codes":
		var row models.ReasonCode
		record, code = &row, "reason code"
		if err = h.DB.First(&row, "id = ?", id).Error; err == nil {
			var count int64
			h.DB.Model(&models.StockMovement{}).Where("reason_code = ?", row.Code).Count(&count)
			if count == 0 {
				h.DB.Model(&models.Adjustment{}).Where("reason_code = ?", row.Code).Count(&count)
			}
			if count > 0 {
				c.JSON(400, gin.H{"error": "cannot delete reason code because it is already used"})
				return
			}
		}
	case "employees":
		h.deleteEmployee(c, id)
		return
	case "suppliers":
		var row models.Supplier
		record, code = &row, "supplier"
		err = h.DB.First(&row, "id = ?", id).Error
	case "customers":
		var row models.Customer
		record, code = &row, "customer"
		err = h.DB.First(&row, "id = ?", id).Error
	default:
		c.JSON(404, gin.H{"error": "master delete is not supported"})
		return
	}
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(404, gin.H{"error": code + " not found"})
			return
		}
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	if err := h.DB.Delete(record).Error; err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"message": code + " deleted"})
}
func (h Handler) ListUnits(c *gin.Context) {
	var r []models.Unit
	h.DB.Order("code").Find(&r)
	c.JSON(200, r)
}
func (h Handler) CreateUnit(c *gin.Context) {
	var r models.Unit
	if h.bindCreate(c, &r) {
		h.create(c, &r)
	}
}
func (h Handler) ListSuppliers(c *gin.Context) {
	var r []models.Supplier
	h.DB.Order("code").Find(&r)
	c.JSON(200, r)
}
func (h Handler) CreateSupplier(c *gin.Context) {
	var r models.Supplier
	if h.bindCreate(c, &r) {
		h.create(c, &r)
	}
}
func (h Handler) ListCustomers(c *gin.Context) {
	var r []models.Customer
	h.DB.Order("code").Find(&r)
	c.JSON(200, r)
}
func (h Handler) CreateCustomer(c *gin.Context) {
	var r models.Customer
	if h.bindCreate(c, &r) {
		h.create(c, &r)
	}
}
func (h Handler) ListCategories(c *gin.Context) {
	var r []models.ProductCategory
	h.DB.Order("code").Find(&r)
	c.JSON(200, r)
}
func (h Handler) CreateCategory(c *gin.Context) {
	var r models.ProductCategory
	if h.bindCreate(c, &r) {
		h.create(c, &r)
	}
}
func (h Handler) ListStorageTypes(c *gin.Context) {
	var r []models.StorageType
	h.DB.Order("code").Find(&r)
	c.JSON(200, r)
}
func (h Handler) CreateStorageType(c *gin.Context) {
	var r models.StorageType
	if h.bindCreate(c, &r) {
		h.create(c, &r)
	}
}
func (h Handler) ListReasonCodes(c *gin.Context) {
	var r []models.ReasonCode
	h.DB.Order("code").Find(&r)
	c.JSON(200, r)
}
func (h Handler) CreateReasonCode(c *gin.Context) {
	var r models.ReasonCode
	if h.bindCreate(c, &r) {
		h.create(c, &r)
	}
}
func (h Handler) ListEmployees(c *gin.Context) {
	var r []models.Employee
	h.DB.Order("code").Find(&r)
	c.JSON(200, r)
}
func (h Handler) CreateEmployee(c *gin.Context) {
	var req struct {
		WriteWarehouses                             []string `json:"write_warehouses"`
		Code, Name, Username, Password, Role, Email string
		Menus                                       []string
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	if demoPassword(req.Password) || len(req.Password) < 12 || len(req.Password) > 72 || strings.TrimSpace(req.Username) == "" || strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.Name) == "" {
		c.JSON(400, gin.H{"error": "name, code and username are required; password must be 12 to 72 bytes"})
		return
	}
	if req.Role != "ADMIN" && req.Role != "SUPERVISOR" && req.Role != "WAREHOUSE" {
		c.JSON(400, gin.H{"error": "invalid role"})
		return
	}
	r := models.Employee{ID: uuid.New(), Code: req.Code, Name: req.Name, Username: req.Username, PasswordHash: auth.HashPassword(req.Password), Role: req.Role, Email: req.Email, Active: true}
	if req.Role != "ADMIN" && req.Menus != nil {
		if !validMenus(req.Menus) {
			c.JSON(400, gin.H{"error": "เลือกเมนูที่ถูกต้องอย่างน้อยหนึ่งรายการ"})
			return
		}
		r.Menus = req.Menus
	}
	if req.Role != "ADMIN" && len(req.WriteWarehouses) > 0 {
		var n int64
		if h.DB.Model(&models.Warehouse{}).Where("code IN ?", req.WriteWarehouses).Count(&n).Error != nil || int(n) != len(req.WriteWarehouses) {
			c.JSON(400, gin.H{"error": "รหัสคลังไม่ถูกต้องหรือซ้ำกัน"})
			return
		}
		r.WriteWarehouses = req.WriteWarehouses
	}
	h.create(c, &r)
}

func (h Handler) ListInventory(c *gin.Context) {
	var r []models.Inventory
	if err := h.DB.Preload("Product").Preload("Location").Order("updated_at desc").Find(&r).Error; err != nil {
		c.JSON(500, gin.H{"error": "unable to load inventory"})
		return
	}
	c.JSON(200, r)
}
func (h Handler) ListLotInventory(c *gin.Context) {
	var r []models.InventoryLot
	query := h.DB.Preload("Product").Preload("Location").Select(`inventory_lots.*, receipts.received_at`).
		Joins(`LEFT JOIN (SELECT product_id,lot_no,MIN(created_at) received_at FROM stock_movements WHERE type='IN' AND COALESCE(reversed_by,'')='' GROUP BY product_id,lot_no) receipts USING(product_id,lot_no)`)
	if c.Query("include_empty") != "true" {
		query = query.Where("qty > 0")
	}
	if err := query.Order("updated_at desc").Find(&r).Error; err != nil {
		c.JSON(500, gin.H{"error": "unable to load lots"})
		return
	}
	c.JSON(200, r)
}
func (h Handler) ListMovements(c *gin.Context) {
	var r []models.StockMovement
	query := h.DB.Preload("Product").Preload("Location")
	if c.Query("mine") == "true" {
		query = query.Where("created_by=?", user(c))
	}
	if typ := c.Query("type"); typ != "" {
		query = query.Where("type = ?", typ)
	}
	query = historyFilter(query, c, "reference")
	if typ := c.Query("type"); (typ == "IN" || typ == "OUT" || typ == "TRANSFER_OUT") && c.Query("documents") == "1" {
		// Keep all lines of each receipt, including older receipts without a receipt ID.
		const key = "COALESCE(NULLIF(document_id,''), NULLIF(receipt_id,''), CASE WHEN reference<>'' THEN json_build_array(reference,(created_at AT TIME ZONE 'Asia/Bangkok')::date,created_by,supplier_code,customer_code,reason_code,CASE WHEN type='IN' THEN note END)::text END, 'row:' || id::text)"
		recent := query.Session(&gorm.Session{}).Model(&models.StockMovement{}).Select(key + " AS document_key").Group("document_key").Order("MAX(created_at) DESC, document_key").Offset(historyOffset(c)).Limit(historyLimit(c, 300))
		query = h.DB.Preload("Product").Preload("Location").Where("type = ?", typ).Where(key+" IN (?)", recent).
			Select("stock_movements.*, " + key + " AS history_key, (SELECT created_by FROM stock_movements rev WHERE stock_movements.reversed_by <> '' AND rev.reference=stock_movements.reversed_by AND rev.type IN ('REV_IN','REV_OUT') LIMIT 1) AS reversal_user, (SELECT created_at FROM stock_movements rev WHERE stock_movements.reversed_by <> '' AND rev.reference=stock_movements.reversed_by AND rev.type IN ('REV_IN','REV_OUT') LIMIT 1) AS reversal_time")
	} else {
		query = query.Offset(historyOffset(c)).Limit(historyLimit(c, 300))
	}
	if err := query.Order("created_at desc,id").Find(&r).Error; err != nil {
		c.JSON(500, gin.H{"error": "unable to load movement history"})
		return
	}
	if exportHistory(c, r) {
		return
	}
	c.JSON(200, r)
}
func (h Handler) ListStockCounts(c *gin.Context) {
	var r []models.StockCount
	recent := historyFilter(h.DB.Model(&models.StockCount{}), c, "document_no").Select("document_no").Group("document_no").Order("MAX(created_at) DESC, document_no").Offset(historyOffset(c)).Limit(historyLimit(c, 100))
	if err := h.DB.Preload("Review", func(q *gorm.DB) *gorm.DB { return q.Select("id", "status", "approved_by", "approved_at") }).Preload("Product").Preload("Location").Where("document_no IN (?)", recent).
		Order("created_at desc, document_no, line_no").Find(&r).Error; err != nil {
		c.JSON(500, gin.H{"error": "unable to load stock counts"})
		return
	}
	if exportHistory(c, r) {
		return
	}
	c.JSON(200, r)
}
func (h Handler) ListAdjustments(c *gin.Context) {
	var r []models.Adjustment
	q := h.DB.Preload("Product").Preload("Location")
	if c.Query("documents") == "1" {
		docs := historyFilter(h.DB.Model(&models.Adjustment{}), c, "document_no").
			Select("document_no").Group("document_no").Order("min(created_at) desc, document_no").Offset(historyOffset(c)).Limit(historyLimit(c, 200))
		q = q.Where("document_no IN (?)", docs).Order("created_at desc, document_no, line_no")
	} else {
		q = historyFilter(q, c, "document_no").Order("created_at desc,id").Offset(historyOffset(c)).Limit(historyLimit(c, 200))
	}
	if err := q.Find(&r).Error; err != nil {
		c.JSON(500, gin.H{"error": "unable to load adjustments"})
		return
	}
	if exportHistory(c, r) {
		return
	}
	c.JSON(200, r)
}

func (h Handler) Receive(c *gin.Context) {
	var req services.ReceiveRequest
	if err := c.ShouldBindBodyWithJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	if req.Items == nil {
		h.applyMovement(c, "IN", "receive completed")
		return
	}
	req.CreatedBy = user(c)
	reference, err := services.ReceiveStock(h.DB, req)
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"message": "receive completed", "reference": reference})
}
func (h Handler) Issue(c *gin.Context) {
	var req services.IssueDocument
	if err := c.ShouldBindBodyWithJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	if req.Lines == nil {
		h.applyMovement(c, "OUT", "issue completed")
		return
	}
	reference, err := services.IssueStock(h.DB, req, user(c))
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"message": "issue completed", "reference": reference})
}
func (h Handler) Reverse(c *gin.Context) {
	var req struct {
		Reason string `json:"reason"`
	}
	if c.ShouldBindJSON(&req) != nil {
		c.JSON(400, gin.H{"error": "invalid reason"})
		return
	}
	reference, err := services.ReverseDocument(h.DB, c.Param("id"), user(c), req.Reason)
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"reference": reference})
}
func (h Handler) applyMovement(c *gin.Context, typ, msg string) {
	var req services.MovementRequest
	if err := c.ShouldBindBodyWithJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	req.CreatedBy = user(c)
	if err := services.ApplyMovement(h.DB, typ, req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"message": msg})
}
func (h Handler) Transfer(c *gin.Context) {
	var document services.TransferDocumentRequest
	if err := c.ShouldBindBodyWithJSON(&document); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	if document.Items != nil {
		document.CreatedBy = user(c)
		reference, err := services.TransferDocument(h.DB, document)
		if err != nil {
			c.JSON(400, gin.H{"error": err.Error()})
			return
		}
		c.JSON(200, gin.H{"message": "transfer completed", "reference": reference})
		return
	}
	var req services.TransferRequest
	if err := c.ShouldBindBodyWithJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	req.CreatedBy = user(c)
	if err := services.TransferStock(h.DB, req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"message": "transfer completed"})
}
func (h Handler) StockCount(c *gin.Context) {
	var doc services.CountDocument
	if err := c.ShouldBindBodyWithJSON(&doc); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	if doc.Items != nil {
		doc.CreatedBy = user(c)
		rows, err := services.ApplyCountDocument(h.DB, doc)
		if err != nil {
			c.JSON(400, gin.H{"error": err.Error()})
			return
		}
		c.JSON(200, gin.H{"message": "stock count saved", "document_no": rows[0].DocumentNo, "data": rows})
		return
	}
	var req services.StockCountRequest
	if err := c.ShouldBindBodyWithJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	req.CreatedBy = user(c)
	row, err := services.ApplyStockCount(h.DB, req)
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"message": "stock count saved; difference requires approval", "data": row})
}
func (h Handler) CreateAdjustment(c *gin.Context) {
	var doc services.AdjustmentDocumentRequest
	if err := c.ShouldBindBodyWithJSON(&doc); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	if doc.Items != nil {
		rows, err := services.CreateAdjustmentDocument(h.DB, doc, user(c))
		if err != nil {
			c.JSON(400, gin.H{"error": err.Error()})
			return
		}
		c.JSON(201, gin.H{"reference": rows[0].DocumentNo, "data": rows})
		return
	}
	var req services.AdjustmentRequest
	if err := c.ShouldBindBodyWithJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	req.RequestedBy = user(c)
	row, err := services.CreateAdjustment(h.DB, req)
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.JSON(201, gin.H{"message": "adjustment submitted for approval", "data": row})
}
func (h Handler) ApproveAdjustment(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(400, gin.H{"error": "invalid id"})
		return
	}
	row, err := services.ApproveAdjustment(h.DB, id, user(c))
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"message": "adjustment approved", "data": row})
}
func (h Handler) RejectAdjustment(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(400, gin.H{"error": "invalid id"})
		return
	}
	row, err := services.RejectAdjustment(h.DB, id, user(c))
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"message": "adjustment rejected", "data": row})
}

func (h Handler) ExportProductsCSV(c *gin.Context) {
	var rows []models.Product
	if h.DB.Order("sku").Find(&rows).Error != nil {
		c.JSON(500, gin.H{"error": "โหลดสินค้าไม่ได้"})
		return
	}
	if c.Query("format") == "xlsx" {
		values := make([][]string, 0, len(rows))
		for _, x := range rows {
			values = append(values, []string{x.SKU, x.Name, x.Barcode, x.Unit, x.CategoryCode, x.StorageType, strconv.FormatFloat(x.MinStock, 'f', -1, 64), strconv.FormatFloat(x.MaxStock, 'f', -1, 64)})
		}
		data, err := excelWorkbook("Products", []string{"sku", "name", "barcode", "unit", "category_code", "storage_type", "min_stock", "max_stock"}, values, -1)
		if err != nil {
			c.JSON(500, gin.H{"error": "สร้าง Excel ไม่ได้"})
			return
		}
		c.Header("Content-Disposition", "attachment; filename=products.xlsx")
		c.Data(200, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", data)
		return
	}
	c.Header("Content-Disposition", "attachment; filename=products.csv")
	c.Header("Content-Type", "text/csv; charset=utf-8")
	_, _ = c.Writer.Write([]byte("\xEF\xBB\xBF"))
	w := csv.NewWriter(c.Writer)
	_ = w.Write([]string{"sku", "name", "barcode", "unit", "category_code", "storage_type", "min_stock"})
	for _, x := range rows {
		_ = w.Write([]string{x.SKU, x.Name, x.Barcode, x.Unit, x.CategoryCode, x.StorageType, strconv.FormatFloat(x.MinStock, 'f', -1, 64)})
	}
	w.Flush()
}
func (h Handler) ProductLabel(c *gin.Context) {
	sku := c.Param("sku")
	var p models.Product
	if err := h.DB.Where("sku=?", sku).First(&p).Error; err != nil {
		c.JSON(404, gin.H{"error": "product not found"})
		return
	}
	c.JSON(200, p)
}
func ParseDate(s string) *time.Time {
	if s == "" {
		return nil
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return nil
	}
	return &t
}
