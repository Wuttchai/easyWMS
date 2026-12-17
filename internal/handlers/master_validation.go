package handlers

import (
	"easywms-demo-v3/internal/models"
	"errors"

	"strings"
)

func requiredMasterFields(values ...*string) error {
	for _, value := range values {
		*value = strings.TrimSpace(*value)
		if *value == "" {
			return errors.New("required master fields must not be blank")
		}
	}
	return nil
}

func (h Handler) validateMaster(value any) error {
	switch row := value.(type) {
	case *models.Product:
		if !models.WholeQuantity(row.MaxStock) || row.MaxStock > 0 && row.MaxStock < row.MinStock {
			return errors.New("ยอดสูงสุดต้องเป็นจำนวนเต็มตั้งแต่ขั้นต่ำขึ้นไป หรือ 0 เพื่อปิด")
		}
		row.Barcode = strings.TrimSpace(row.Barcode)
		if err := requiredMasterFields(&row.SKU, &row.Name); err != nil {
			return err
		}
		row.Unit = strings.TrimSpace(row.Unit)
		if row.Unit == "" {
			row.Unit = "PCS"
		}
		if !models.WholeQuantity(row.MinStock) {
			return errors.New("min_stock ต้องเป็นจำนวนเต็มตั้งแต่ 0 ขึ้นไป")
		}
	case *models.Warehouse:
		return requiredMasterFields(&row.Code, &row.Name)
	case *models.Zone:
		if err := requiredMasterFields(&row.Code, &row.Name, &row.WarehouseCode); err != nil {
			return err
		}
		var warehouse models.Warehouse
		if err := h.DB.Where("code=?", row.WarehouseCode).First(&warehouse).Error; err != nil {
			return errors.New("warehouse not found")
		}
	case *models.Location:
		return requiredMasterFields(&row.Code, &row.Name, &row.WarehouseCode, &row.ZoneCode)
	case *models.Unit:
		return requiredMasterFields(&row.Code, &row.Name)
	case *models.ProductCategory:
		return requiredMasterFields(&row.Code, &row.Name)
	case *models.StorageType:
		return requiredMasterFields(&row.Code, &row.Name)
	case *models.Supplier:
		return requiredMasterFields(&row.Code, &row.Name)
	case *models.Customer:
		return requiredMasterFields(&row.Code, &row.Name)
	case *models.ReasonCode:
		if err := requiredMasterFields(&row.Code, &row.Name, &row.MovementType); err != nil {
			return err
		}
		switch row.MovementType {
		case "IN", "OUT", "TRANSFER", "ADJUST":
		default:
			return errors.New("invalid reason movement type")
		}
	case *models.Employee:
		return requiredMasterFields(&row.Code, &row.Name, &row.Username)
	}
	return nil
}
