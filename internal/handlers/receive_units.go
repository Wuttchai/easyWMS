package handlers

import (
	"errors"
	"math"
	"strings"

	"easywms-demo-v3/internal/models"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (h Handler) SaveReceiveUnits(c *gin.Context) {
	var input struct {
		BaseUnit string                      `json:"base_unit" binding:"required"`
		Units    []models.ProductReceiveUnit `json:"units" binding:"required"`
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil || c.ShouldBindJSON(&input) != nil {
		c.JSON(400, gin.H{"error": "ข้อมูลหน่วยรับไม่ถูกต้อง"})
		return
	}
	err = h.DB.Transaction(func(tx *gorm.DB) error {
		var product models.Product
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&product, "id = ?", id).Error; err != nil || product.Unit != input.BaseUnit {
			return errors.New("ข้อมูลสินค้าเปลี่ยนแล้ว กรุณาโหลดใหม่")
		}
		seen := map[string]bool{product.Unit: true}
		codes := make([]string, 0, len(input.Units))
		for i := range input.Units {
			u := &input.Units[i]
			u.UnitCode = strings.TrimSpace(u.UnitCode)
			if u.UnitCode == "" || seen[u.UnitCode] || u.Factor <= 0 || math.IsInf(u.Factor, 0) || math.IsNaN(u.Factor) {
				return errors.New("เลือกหน่วยรับไม่ซ้ำกันและระบุอัตราแปลงมากกว่า 0")
			}
			seen[u.UnitCode] = true
			codes = append(codes, u.UnitCode)
			u.ProductID, u.BaseUnit = id, product.Unit
		}
		if len(codes) > 0 {
			var count int64
			if err := tx.Model(&models.Unit{}).Where("code IN ?", codes).Count(&count).Error; err != nil || count != int64(len(codes)) {
				return errors.New("ไม่พบหน่วยรับใน Unit Master")
			}
		}
		if err := tx.Where("product_id = ?", id).Delete(&models.ProductReceiveUnit{}).Error; err != nil {
			return errors.New("ไม่สามารถปรับปรุงหน่วยรับได้")
		}
		if len(input.Units) > 0 {
			if err := tx.Omit(clause.Associations).Create(&input.Units).Error; err != nil {
				return errors.New("บันทึกไม่สำเร็จ กรุณาตรวจสอบหน่วยใน Unit Master")
			}
		}
		return nil
	})
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"units": input.Units})
}
