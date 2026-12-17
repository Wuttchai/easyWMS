package services

import (
	"easywms-demo-v3/internal/models"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"strings"
	"time"
)

func ApplyStockCount(db *gorm.DB, req StockCountRequest) (*models.StockCount, error) {
	rows, err := ApplyCountDocument(db, CountDocument{
		Reference: req.Reference, ReasonCode: req.ReasonCode, CreatedBy: req.CreatedBy,
		Items: []CountItem{{SKU: req.SKU, LocationCode: req.LocationCode, LotNo: req.LotNo, CountedQty: &req.CountedQty}},
	})
	if err != nil {
		return nil, err
	}
	return &rows[0], nil
}

func ApplyCountDocument(db *gorm.DB, req CountDocument) ([]models.StockCount, error) {
	if len(req.Items) == 0 {
		return nil, errors.New("กรุณาเพิ่มรายการตรวจนับ")
	}
	doc := strings.TrimSpace(req.Reference)
	now := time.Now()
	if doc == "" {
		var err error
		doc, err = documentNumber(db, "COUNT")
		if err != nil {
			return nil, err
		}
	}
	rows := make([]models.StockCount, len(req.Items))
	err := db.Transaction(func(tx *gorm.DB) error {
		products := make(map[string]uuid.UUID)
		type pair struct{ product, location uuid.UUID }
		seen := make(map[pair]map[string]bool)
		for i, item := range req.Items {
			if item.CountedQty == nil || !models.WholeQuantity(*item.CountedQty) || (item.SystemQty != nil && !models.WholeQuantity(*item.SystemQty)) {
				return fmt.Errorf("แถวที่ %d กรุณากรอกจำนวนเต็มตั้งแต่ 0 ขึ้นไป", i+1)
			}
			p, l, err := findProductLocation(tx, item.SKU, item.LocationCode)
			if err != nil {
				return fmt.Errorf("แถวที่ %d: %w", i+1, err)
			}
			lot := strings.TrimSpace(item.LotNo)
			key := pair{p.ID, l.ID}
			if seen[key] == nil {
				seen[key] = make(map[string]bool)
			}
			lots := seen[key]
			if lots[lot] || lots[""] || (lot == "" && len(lots) > 0) {
				return fmt.Errorf("แถวที่ %d ตรวจนับซ้ำ หรือรวมยอดทุก Lot กับราย Lot ในตำแหน่งเดียวกัน", i+1)
			}
			lots[lot] = true
			products[p.ID.String()] = p.ID
			rows[i] = models.StockCount{ID: uuid.New(), DocumentNo: doc, LineNo: i + 1, CreatedAt: now, CreatedBy: req.CreatedBy,
				ProductID: p.ID, LocationID: l.ID, Unit: p.Unit, LotNo: lot, CountedQty: *item.CountedQty, ReasonCode: req.ReasonCode}
		}
		if err := lockProducts(tx, products); err != nil {
			return err
		}
		var existing int64
		if err := tx.Model(&models.StockCount{}).Where("document_no = ?", doc).Count(&existing).Error; err != nil {
			return err
		}
		if existing > 0 {
			return errors.New("เลขที่เอกสารตรวจนับนี้ถูกใช้แล้ว")
		}
		for i := range rows {
			if err := saveCountLine(tx, &rows[i], req.Items[i].SystemQty); err != nil {
				return fmt.Errorf("แถวที่ %d: %w", i+1, err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func saveCountLine(tx *gorm.DB, req *models.StockCount, expected *float64) error {
	inv, err := getInventoryForUpdate(tx, req.ProductID, req.LocationID)
	if err != nil {
		return err
	}
	systemQty := inv.Qty
	if req.LotNo != "" {
		var lot models.InventoryLot
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("product_id=? AND location_id=? AND lot_no=?", req.ProductID, req.LocationID, req.LotNo).First(&lot).Error; err != nil {
			return errors.New("lot not found at this location; receive new lots first")
		}
		systemQty = lot.Qty
	} else if req.CountedQty != inv.Qty {
		var tracked int64
		if err := tx.Model(&models.InventoryLot{}).Where("product_id=? AND location_id=? AND qty>0", req.ProductID, req.LocationID).Count(&tracked).Error; err != nil {
			return err
		}
		if tracked > 0 {
			return errors.New("select a lot when counting tracked stock with a difference")
		}
	}
	if !models.WholeQuantity(systemQty) {
		return errors.New("ยอดเดิมไม่ใช่จำนวนเต็ม กรุณาตรวจสอบยอด")
	}
	if expected != nil && *expected != systemQty {
		return errors.New("ยอดสต็อกเปลี่ยนระหว่างตรวจนับ กรุณาโหลดข้อมูลใหม่และตรวจนับอีกครั้ง")
	}
	diff := req.CountedQty - systemQty
	req.SystemQty, req.Difference, req.Status = systemQty, diff, "COMPLETED"
	if diff != 0 {
		dir := "IN"
		qty := diff
		if diff < 0 {
			dir = "OUT"
			qty = -diff
		}
		adj := models.Adjustment{ID: uuid.New(), DocumentNo: fmt.Sprintf("ADJ-%s-%03d", req.DocumentNo, req.LineNo), ProductID: req.ProductID, LocationID: req.LocationID, LotNo: req.LotNo, Qty: qty, Direction: dir, ReasonCode: req.ReasonCode, Note: fmt.Sprintf("Stock count %.0f -> %.0f", systemQty, req.CountedQty), Status: "PENDING", RequestedBy: req.CreatedBy}
		if err := tx.Create(&adj).Error; err != nil {
			return err
		}
		req.Status = "PENDING_APPROVAL"
		req.AdjustmentID = &adj.ID
	}
	return tx.Create(req).Error
}
