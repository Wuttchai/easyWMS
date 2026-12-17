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

func documentNumber(db *gorm.DB, kind string) (string, error) {
	var prefix string
	if err := db.Model(&models.Company{}).Where("id=1").Select("prefix").Scan(&prefix).Error; err != nil {
		return "", err
	}
	if prefix != "" {
		prefix += "-"
	}
	key := prefix + kind + "-" + time.Now().In(time.FixedZone("ICT", 7*3600)).Format("20060102")
	var n int64
	err := db.Raw(`INSERT INTO document_counters ("key","last") VALUES (?,1)
 ON CONFLICT ("key") DO UPDATE SET "last"=document_counters."last"+1 RETURNING "last"`, key).Scan(&n).Error
	return fmt.Sprintf("%s-%05d", key, n), err
}

type IssueLine struct {
	SKU          string  `json:"sku" binding:"required"`
	LocationCode string  `json:"location_code" binding:"required"`
	Qty          float64 `json:"qty" binding:"required,gt=0"`
	LotNo        string  `json:"lot_no"`
}
type IssueDocument struct {
	Lines     []IssueLine `json:"items" binding:"omitempty,dive"`
	Purpose   string      `json:"issue_purpose"`
	Customer  string      `json:"customer_code"`
	Reference string      `json:"reference"`
	Reason    string      `json:"reason_code"`
	Note      string      `json:"note"`
}

func IssueStock(db *gorm.DB, req IssueDocument, user string) (string, error) {
	if len(req.Lines) == 0 {
		return "", errors.New("กรุณาเพิ่มรายการเบิก")
	}
	ref := strings.TrimSpace(req.Reference)
	id := uuid.NewString()
	err := db.Transaction(func(tx *gorm.DB) error {
		if ref == "" {
			var err error
			ref, err = documentNumber(tx, "ISS")
			if err != nil {
				return err
			}
		}
		products := map[string]uuid.UUID{}
		for i, x := range req.Lines {
			p, _, err := findProductLocation(tx, x.SKU, x.LocationCode)
			if err != nil {
				return fmt.Errorf("แถวที่ %d: %w", i+1, err)
			}
			products[p.ID.String()] = p.ID
		}
		if err := lockProducts(tx, products); err != nil {
			return err
		}
		for i, x := range req.Lines {
			err := ApplyMovement(tx, "OUT", MovementRequest{documentID: id, SKU: x.SKU, LocationCode: x.LocationCode, Qty: x.Qty, LotNo: strings.TrimSpace(x.LotNo), IssuePurpose: req.Purpose, CustomerCode: req.Customer, CreatedBy: user, Reference: ref, ReasonCode: req.Reason, Note: req.Note})
			if err != nil {
				return fmt.Errorf("แถวที่ %d: %w", i+1, err)
			}
		}
		return nil
	})
	return ref, err
}

// Reverse the exact original lots. Never rerun transfer allocation or delete history.
func ReverseDocument(db *gorm.DB, id, user, reason string) (string, error) {
	if _, err := uuid.Parse(id); err != nil || strings.TrimSpace(reason) == "" {
		return "", errors.New("กรุณาระบุเอกสารและเหตุผล")
	}
	var ref string
	err := db.Transaction(func(tx *gorm.DB) error {
		var rows []models.StockMovement
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("document_id=?", id).Order("created_at desc,id").Find(&rows).Error; err != nil {
			return err
		}
		if len(rows) == 0 {
			return errors.New("ไม่พบเอกสาร")
		}
		products := map[string]uuid.UUID{}
		for _, m := range rows {
			if strings.HasPrefix(m.Reference, "WMS/") {
				var n int64
				if err := tx.Model(&models.WarehouseOrder{}).Where("reference=?", strings.TrimPrefix(m.Reference, "WMS/")).Count(&n).Error; err != nil {
					return err
				}
				if n > 0 {
					return errors.New("เอกสารนี้มาจากใบงาน กรุณาทำรายการคืนสินค้าผ่านเมนูใบงาน")
				}
			}
			if m.ReversedBy != "" {
				return errors.New("เอกสารนี้กลับรายการแล้ว")
			}
			switch m.Type {
			case "IN", "OUT", "TRANSFER_IN", "TRANSFER_OUT":
			default:
				return errors.New("เอกสารนี้ไม่รองรับการกลับรายการ")
			}
			products[m.ProductID.String()] = m.ProductID
		}
		var err error
		ref, err = documentNumber(tx, "REV")
		if err != nil {
			return err
		}
		if err := lockProducts(tx, products); err != nil {
			return err
		}
		// Undo incoming lines before crediting the original source.
		for _, debit := range []bool{true, false} {
			for _, m := range rows {
				if (m.Type == "IN" || m.Type == "TRANSFER_IN") != debit {
					continue
				}
				inv, err := getInventoryForUpdate(tx, m.ProductID, m.LocationID)
				if err != nil {
					return err
				}
				delta, kind := m.Qty, "REV_IN"
				if debit {
					delta, kind = -m.Qty, "REV_OUT"
				}
				if inv.Qty+delta < 0 {
					return errors.New("ยอดคงเหลือไม่พอสำหรับกลับรายการ")
				}
				if m.LotNo != "" {
					lot, err := getLotForUpdate(tx, m.ProductID, m.LocationID, m.LotNo)
					if err != nil {
						return err
					}
					if lot.Qty+delta < 0 || lot.Qty > 0 && (!datesEqual(lot.MfgDate, m.MfgDate) || !datesEqual(lot.ExpDate, m.ExpDate)) {
						return errors.New("ยอดหรือวันที่ Lot ไม่ตรงกับเอกสารเดิม")
					}
					lot.MfgDate, lot.ExpDate = m.MfgDate, m.ExpDate
					lot.Qty += delta
					if err := tx.Save(lot).Error; err != nil {
						return err
					}
				} else if debit {
					free, err := untrackedStock(tx, inv)
					if err != nil {
						return err
					}
					if free < m.Qty {
						return errors.New("ยอดที่ไม่ระบุ Lot ไม่เพียงพอ")
					}
				}
				if !models.WholeQuantity(inv.Qty + delta) {
					return errors.New("ยอดหลังกลับรายการต้องเป็นจำนวนเต็มที่รองรับ")
				}
				inv.Qty += delta
				if err := tx.Save(inv).Error; err != nil {
					return err
				}
				movement := models.StockMovement{ID: uuid.New(), ProductID: m.ProductID, LocationID: m.LocationID, Type: kind, Qty: m.Qty, LotNo: m.LotNo, MfgDate: m.MfgDate, ExpDate: m.ExpDate, Reference: ref, ReasonCode: "REV", Note: m.Reference + " · " + reason, CreatedBy: user}
				if err := tx.Create(&movement).Error; err != nil {
					return err
				}
			}
		}
		return tx.Model(&models.StockMovement{}).Where("document_id=?", id).Update("reversed_by", ref).Error
	})
	return ref, err
}
