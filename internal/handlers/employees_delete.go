package handlers

import (
	"easywms-demo-v3/internal/models"
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (h Handler) deleteEmployee(c *gin.Context, id uuid.UUID) {
	if c.GetString("user_id") == id.String() {
		c.JSON(400, gin.H{"error": "cannot delete your own account"})
		return
	}
	status := 500
	err := h.DB.Transaction(func(tx *gorm.DB) error {
		// Serialize account deletions, including rechecking the caller after waiting.
		if err := tx.Exec("SELECT pg_advisory_xact_lock(9371043)").Error; err != nil {
			return err
		}
		var caller models.Employee
		if err := tx.Where("id=? AND active=? AND role=?", c.GetString("user_id"), true, "ADMIN").First(&caller).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				status = 403
				return errors.New("administrator account is no longer active")
			}
			return err
		}
		var account models.Employee
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&account, "id=?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				status = 404
				return errors.New("employee not found")
			}
			return err
		}
		if err := protectLastAdmin(tx, account); err != nil {
			status = 400
			return err
		}
		for _, query := range []*gorm.DB{
			tx.Model(&models.StockMovement{}).Where("created_by=?", account.Username),
			tx.Model(&models.StockCount{}).Where("created_by=?", account.Username),
			tx.Model(&models.Adjustment{}).Where("requested_by=? OR approved_by=?", account.Username, account.Username),
		} {
			var count int64
			if err := query.Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				status = 400
				return errors.New("cannot delete employee because the account is used in audit history")
			}
		}
		return tx.Delete(&account).Error
	})
	if err != nil {
		message := err.Error()
		if status == 500 {
			message = "unable to delete employee"
		}
		c.JSON(status, gin.H{"error": message})
		return
	}
	c.JSON(200, gin.H{"message": "employee deleted"})
}

func protectLastAdmin(tx *gorm.DB, account models.Employee) error {
	if account.Role != "ADMIN" || !account.Active {
		return nil
	}
	var count int64
	if err := tx.Model(&models.Employee{}).Where("role=? AND active=?", "ADMIN", true).Count(&count).Error; err != nil {
		return err
	}
	if count <= 1 {
		return errors.New("cannot delete the last active administrator")
	}
	return nil
}
