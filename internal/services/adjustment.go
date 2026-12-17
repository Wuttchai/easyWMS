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

type AdjustmentDocumentRequest struct {
	Items      []AdjustmentRequest `json:"items" binding:"omitempty,dive"`
	Reference  string              `json:"reference"`
	ReasonCode string              `json:"reason_code"`
	Note       string              `json:"note"`
}

func CreateAdjustmentDocument(db *gorm.DB, req AdjustmentDocumentRequest, user string) ([]models.Adjustment, error) {
	if len(req.Items) == 0 {
		return nil, errors.New("at least one adjustment item is required")
	}
	rows := make([]models.Adjustment, 0, len(req.Items))
	err := db.Transaction(func(tx *gorm.DB) error {
		ref := strings.TrimSpace(req.Reference)
		for i, item := range req.Items {
			item.Reference, item.RequestedBy = ref, user
			item.ReasonCode, item.Note = req.ReasonCode, req.Note
			row, err := createAdjustmentLine(tx, item, i+1)
			if err != nil {
				return fmt.Errorf("item %d (%s): %w", i+1, item.SKU, err)
			}
			ref = row.DocumentNo
			rows = append(rows, *row)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func CreateAdjustment(db *gorm.DB, req AdjustmentRequest) (*models.Adjustment, error) {
	return createAdjustmentLine(db, req, 1)
}

func createAdjustmentLine(db *gorm.DB, req AdjustmentRequest, line int) (*models.Adjustment, error) {
	if !validQuantity(req.Qty) {
		return nil, errors.New("จำนวนสินค้าต้องเป็นจำนวนเต็มตั้งแต่ 1 ขึ้นไป")
	}
	p, l, err := findProductLocation(db, req.SKU, req.LocationCode)
	if err != nil {
		return nil, err
	}
	dir := req.Direction
	req.LotNo = strings.TrimSpace(req.LotNo)
	if req.LotNo != "" {
		var lot models.InventoryLot
		if err := db.Where("product_id=? AND location_id=? AND lot_no=?", p.ID, l.ID, req.LotNo).First(&lot).Error; err != nil {
			return nil, errors.New("lot not found at this location; receive new lots first")
		}
	}
	if dir != "IN" && dir != "OUT" {
		return nil, errors.New("direction must be IN or OUT")
	}
	doc := req.Reference
	if doc == "" {
		doc, err = documentNumber(db, "ADJ")
		if err != nil {
			return nil, err
		}
	}
	row := models.Adjustment{ID: uuid.New(), DocumentNo: doc, ProductID: p.ID, LocationID: l.ID, Qty: req.Qty, Direction: dir, ReasonCode: req.ReasonCode, Note: req.Note, Status: "PENDING", RequestedBy: req.RequestedBy}
	row.LotNo = req.LotNo
	row.LineNo = line
	return &row, db.Create(&row).Error
}

func ApproveAdjustment(db *gorm.DB, id uuid.UUID, user string) (*models.Adjustment, error) {
	var out models.Adjustment
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&out, "id=?", id).Error; err != nil {
			return err
		}
		if out.Status != "PENDING" {
			return errors.New("adjustment is not pending")
		}
		if !validQuantity(out.Qty) {
			return errors.New("ยอดปรับต้องเป็นจำนวนเต็มตั้งแต่ 1 ขึ้นไป")
		}
		if err := lockProduct(tx, out.ProductID); err != nil {
			return err
		}
		inv, err := getInventoryForUpdate(tx, out.ProductID, out.LocationID)
		if err != nil {
			return err
		}
		typ := "ADJUST_IN"
		var lot *models.InventoryLot
		if out.LotNo != "" {
			lot = &models.InventoryLot{}
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("product_id=? AND location_id=? AND lot_no=?", out.ProductID, out.LocationID, out.LotNo).First(lot).Error; err != nil {
				return errors.New("lot not found at this location")
			}
		}
		var counts []models.StockCount
		if err := tx.Where("adjustment_id=?", out.ID).Find(&counts).Error; err != nil {
			return err
		}
		for _, count := range counts {
			current := inv.Qty
			if count.LotNo != "" && lot != nil {
				current = lot.Qty
			}
			if current != count.SystemQty {
				return errors.New("stock changed since counting; reject and recount")
			}
		}
		if out.Direction == "OUT" {
			free := 0.0
			if lot != nil {
				free = lot.Qty
			} else {
				free, err = untrackedStock(tx, inv)
				if err != nil {
					return err
				}
			}
			if out.Qty > free {
				return errors.New("insufficient stock in selected lot or untracked stock; select the correct lot")
			}
			if inv.Qty < out.Qty {
				return errors.New("insufficient stock for adjustment")
			}
			inv.Qty -= out.Qty
			if lot != nil {
				lot.Qty -= out.Qty
			}
			typ = "ADJUST_OUT"
		} else {
			if out.Qty > models.MaxStockQuantity-inv.Qty {
				return errors.New("ยอดปรับรวมเกินขอบเขตจำนวนเต็มที่รองรับ")
			}
			inv.Qty += out.Qty
			if lot != nil {
				lot.Qty += out.Qty
			}
		}
		if lot != nil {
			if err := tx.Save(lot).Error; err != nil {
				return err
			}
		}
		if err := tx.Save(inv).Error; err != nil {
			return err
		}
		now := time.Now()
		out.Status = "APPROVED"
		out.ApprovedBy = user
		out.ApprovedAt = &now
		if err := tx.Save(&out).Error; err != nil {
			return err
		}
		if err := tx.Model(&models.StockCount{}).Where("adjustment_id = ? AND status = ?", out.ID, "PENDING_APPROVAL").Update("status", "COMPLETED").Error; err != nil {
			return err
		}
		return tx.Create(&models.StockMovement{ID: uuid.New(), ProductID: out.ProductID, LocationID: out.LocationID, LotNo: out.LotNo, Type: typ, Qty: out.Qty, Reference: out.DocumentNo, ReasonCode: out.ReasonCode, Note: out.Note, CreatedBy: user}).Error
	})
	return &out, err
}

func RejectAdjustment(db *gorm.DB, id uuid.UUID, user string) (*models.Adjustment, error) {
	var row models.Adjustment
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, "id=?", id).Error; err != nil {
			return err
		}
		if row.Status != "PENDING" {
			return errors.New("adjustment is not pending")
		}
		now := time.Now()
		row.Status = "REJECTED"
		row.ApprovedBy = user
		row.ApprovedAt = &now
		if err := tx.Save(&row).Error; err != nil {
			return err
		}
		return tx.Model(&models.StockCount{}).Where("adjustment_id = ? AND status = ?", row.ID, "PENDING_APPROVAL").Update("status", "REJECTED").Error
	})
	return &row, err
}
