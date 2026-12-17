package handlers

import (
	"easywms-demo-v3/internal/models"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type catalogError string

func (e catalogError) Error() string { return string(e) }

// Serialize changes to the shared SKU/barcode namespace, including whole CSV imports.
func lockCatalog(tx *gorm.DB) error { return tx.Exec("SELECT pg_advisory_xact_lock(947216,1)").Error }

func checkCodes(tx *gorm.DB, p models.Product) error {
	codes := []string{p.SKU}
	if p.Barcode != "" {
		codes = append(codes, p.Barcode)
	}
	var n int64
	if err := tx.Model(&models.Product{}).Where("id <> ? AND (sku IN ? OR barcode IN ?)", p.ID, codes, codes).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return catalogError(fmt.Sprintf("SKU หรือ Barcode ซ้ำกับสินค้าอื่น (%s)", p.SKU))
	}
	return nil
}

func checkUnit(tx *gorm.DB, old, next models.Product) error {
	if old.Unit == next.Unit {
		return nil
	}
	for _, m := range []any{&models.Inventory{}, &models.InventoryLot{}, &models.StockMovement{}, &models.ProductReceiveUnit{}, &models.Adjustment{}, &models.StockCount{}} {
		var n int64
		if err := tx.Model(m).Where("product_id=?", old.ID).Count(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			return catalogError("เปลี่ยนหน่วยหลักไม่ได้ เนื่องจากมีประวัติหรือหน่วยรับแล้ว: " + old.SKU)
		}
	}
	return nil
}

func (h Handler) EditProduct(c *gin.Context) {
	var p models.Product
	if !h.bindCreate(c, &p) {
		return
	}
	h.saveProduct(c, &p, true)
}
func (h Handler) saveProduct(c *gin.Context, p *models.Product, edit bool) {
	if err := h.validateMaster(p); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	p.ReceiveUnits = nil
	p.ID = uuid.New()
	err := h.DB.Transaction(func(tx *gorm.DB) error {
		if err := lockCatalog(tx); err != nil {
			return err
		}
		if edit {
			id, err := uuid.Parse(c.Param("id"))
			if err != nil {
				return err
			}
			var old models.Product
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&old, "id=?", id).Error; err != nil {
				return err
			}
			if p.SKU != old.SKU {
				return errors.New("ไม่สามารถเปลี่ยน SKU ได้")
			}
			if err := checkUnit(tx, old, *p); err != nil {
				return err
			}
			p.ID, p.CreatedAt = id, old.CreatedAt
			if old.SerialTracked != p.SerialTracked {
				var count int64
				if tx.Model(&models.Inventory{}).Where("product_id=? AND qty>0", id).Count(&count).Error != nil || count > 0 {
					return errors.New("เปลี่ยนการติดตาม Serial ได้เมื่อสต็อกเป็นศูนย์เท่านั้น")
				}
			}
		}
		if err := checkCodes(tx, *p); err != nil {
			return err
		}
		if edit {
			return tx.Omit(clause.Associations).Save(p).Error
		}
		return tx.Create(p).Error
	})
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	if edit {
		c.JSON(200, p)
	} else {
		c.JSON(201, p)
	}
}
