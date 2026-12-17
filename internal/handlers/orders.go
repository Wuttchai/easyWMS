package handlers

import (
	"easywms-demo-v3/internal/models"
	"easywms-demo-v3/internal/services"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm/clause"
	"slices"
	"strings"
	"time"
)

// Product locks serialize reservations with other stock writers. Check final
// balances after all lines are applied, before committing the mutation.
const heldStockSQL = `WITH held AS (
 SELECT product_id,location_id,lot,sum(qty-done) AS amount FROM warehouse_orders
 WHERE status IN ('RESERVED','PICKED','PACKED','HOLD') GROUP BY product_id,location_id,lot
)
SELECT EXISTS(SELECT 1 FROM held h
 LEFT JOIN inventories i USING(product_id,location_id)
 WHERE h.amount > CASE WHEN h.lot='' THEN COALESCE(i.qty,0)-
 COALESCE((SELECT SUM(qty) FROM inventory_lots WHERE product_id=h.product_id AND location_id=h.location_id),0)
 ELSE COALESCE((SELECT qty FROM inventory_lots WHERE product_id=h.product_id AND location_id=h.location_id AND lot_no=h.lot),0) END)`

func orderMenu(kind string) string {
	switch kind {
	case "PO", "CUSTOMER_RETURN":
		return "receive"
	case "SO", "SUPPLIER_RETURN":
		return "issue"
	case "QC":
		return "adjustment"
	}
	return ""
}

// POST is always called inside Mutation, so both stock and order status roll back together.
func (h Handler) Orders(c *gin.Context) {
	kind := c.Param("kind")
	bad := func(s string) { c.JSON(400, gin.H{"error": s}) }
	if orderMenu(kind) == "" {
		bad("ประเภทงานไม่ถูกต้อง")
		return
	}
	scope := c.GetStringSlice("write_warehouses")
	db := h.DB
	if c.Request.Method == "GET" {
		var rows []models.WarehouseOrder
		q := db.Where("kind=?", kind)
		if len(scope) > 0 {
			q = q.Where("location_id IN (SELECT id FROM locations WHERE warehouse_code IN ?)", scope)
		}
		if c.Query("closed") != "true" {
			q = q.Where("status NOT IN ('DONE','CANCELLED','RELEASED')")
		}
		if q.Preload("Product").Preload("Location").Order("updated_at DESC").Offset(historyOffset(c)).Limit(100).Find(&rows).Error != nil {
			bad("โหลดงานไม่สำเร็จ")
			return
		}
		c.JSON(200, rows)
		return
	}
	var in struct {
		ID, Action, SKU, Location, Lot, Party, Reference, Tracking, Status string
		Qty, Done                                                          int64
		Expiry                                                             *time.Time
	}
	if c.ShouldBindJSON(&in) != nil {
		bad("ตรวจสอบจำนวนเต็มและข้อมูลใบงาน")
		return
	}
	var r models.WarehouseOrder
	lock := clause.Locking{Strength: "UPDATE"}
	create := in.Action == "create"
	if create {
		r = models.WarehouseOrder{ID: uuid.NewString(), Kind: kind, Party: strings.TrimSpace(in.Party), Reference: strings.TrimSpace(in.Reference), Qty: in.Qty, Lot: strings.TrimSpace(in.Lot), Expiry: in.Expiry, CreatedBy: user(c), Status: "OPEN"}
		if r.Qty < 1 || r.Qty > models.MaxStockQuantity || r.Reference == "" || len(r.Reference) > 150 || len(r.Lot) > 150 || len(r.Party) > 150 || (r.Expiry != nil && r.Lot == "") {
			bad("ตรวจสอบเลขที่ใบงาน จำนวน และ Lot")
			return
		}
		if db.First(&r.Product, "sku=?", strings.TrimSpace(in.SKU)).Error != nil || db.First(&r.Location, "code=?", strings.TrimSpace(in.Location)).Error != nil {
			bad("ไม่พบ SKU หรือจุดเก็บ")
			return
		}
		r.ProductID = r.Product.ID
		r.LocationID = r.Location.ID
		if kind == "SO" {
			r.Status = "RESERVED"
		}
		if kind == "QC" {
			r.Status = "HOLD"
		}
		if kind == "SO" || kind == "CUSTOMER_RETURN" {
			var customer models.Customer
			if db.First(&customer, "code=?", r.Party).Error != nil {
				bad("ไม่พบลูกค้า")
				return
			}
		} else if kind != "QC" {
			var supplier models.Supplier
			if db.First(&supplier, "code=?", r.Party).Error != nil {
				bad("ไม่พบผู้ขาย")
				return
			}
		}
	} else {
		if db.Clauses(lock).Preload("Location").Preload("Product").First(&r, "id=? AND kind=?", in.ID, kind).Error != nil || r.Status != in.Status || r.Done != in.Done {
			bad("ใบงานเปลี่ยนแปลงแล้ว กรุณาโหลดใหม่")
			return
		}
	}
	if len(scope) > 0 && !slices.Contains(scope, r.Location.WarehouseCode) {
		c.JSON(403, gin.H{"error": "ไม่มีสิทธิ์ในคลังนี้"})
		return
	}
	if db.Clauses(lock).First(&models.Product{}, "id=?", r.ProductID).Error != nil {
		bad("ไม่พบสินค้า")
		return
	}
	if create {
		if db.Omit(clause.Associations).Create(&r).Error != nil {
			bad("สร้างไม่ได้ ตรวจเลขที่ใบงานซ้ำ")
			return
		}
	} else {
		switch {
		case in.Action == "cancel" && (r.Status == "OPEN" || r.Status == "RESERVED" || r.Status == "PICKED" || r.Status == "PACKED"):
			r.Status = "CANCELLED"
		case in.Action == "release" && r.Status == "HOLD" && c.GetString("role") != "WAREHOUSE":
			r.Status = "RELEASED"
		case in.Action == "pick" && r.Status == "RESERVED":
			r.Status = "PICKED"
		case in.Action == "pack" && r.Status == "PICKED":
			r.Status = "PACKED"
		case in.Action == "post" && (r.Status == "PACKED" || r.Status == "OPEN"):
			if in.Qty < 1 || in.Qty > r.Qty-r.Done {
				bad("จำนวนเกินยอดค้าง")
				return
			}
			ref := "WMS/" + r.Reference
			note := kind + " " + r.Party
			if orderMenu(kind) == "receive" {
				req := services.ReceiveRequest{Reference: ref, CreatedBy: user(c), Note: note, Items: []services.ReceiveItem{{SKU: r.Product.SKU, LocationCode: r.Location.Code, Qty: float64(in.Qty), LotNo: r.Lot, ExpDate: r.Expiry}}}
				if kind == "PO" {
					req.SupplierCode = r.Party
				}
				if _, err := services.ReceiveStock(db, req); err != nil {
					bad(err.Error())
					return
				}
			} else {
				req := services.IssueDocument{Reference: ref, Note: note, Lines: []services.IssueLine{{SKU: r.Product.SKU, LocationCode: r.Location.Code, Qty: float64(in.Qty), LotNo: r.Lot}}}
				if kind == "SO" {
					r.Tracking = strings.TrimSpace(in.Tracking)
					if r.Tracking == "" || len(r.Tracking) > 150 || in.Qty != r.Qty {
						bad("กรุณาระบุเลขติดตามและส่งเต็มจำนวน")
						return
					}
					req.Purpose = "CUSTOMER"
					req.Customer = r.Party
				}
				if _, err := services.IssueStock(db, req, user(c)); err != nil {
					bad(err.Error())
					return
				}
			}
			r.Done += in.Qty
			if r.Done == r.Qty {
				r.Status = "DONE"
			}
		default:
			bad("ไม่สามารถทำรายการในสถานะนี้")
			return
		}
		if db.Model(&r).Select("Status", "Tracking", "Done", "UpdatedAt").Updates(&r).Error != nil {
			bad("บันทึกสถานะไม่ได้")
			return
		}
	}
	c.JSON(200, gin.H{"id": r.ID, "reference": r.Reference, "status": r.Status, "done": r.Done, "tracking": r.Tracking})
}
