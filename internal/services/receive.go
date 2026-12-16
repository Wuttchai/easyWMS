package services

import (
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func ReceiveStock(db *gorm.DB, req ReceiveRequest) (string, error) {
	if len(req.Items) == 0 {
		return "", errors.New("at least one receive item is required")
	}
	reference := strings.TrimSpace(req.Reference)
	if reference == "" {
		var err error
		reference, err = documentNumber(db, "RCV")
		if err != nil {
			return "", err
		}
	}
	receiptID := uuid.NewString()
	err := db.Transaction(func(tx *gorm.DB) error {
		products := make(map[string]uuid.UUID)
		for index, item := range req.Items {
			product, _, err := findProductLocation(tx, item.SKU, item.LocationCode)
			if err != nil {
				return fmt.Errorf("item %d (%s): %w", index+1, item.SKU, err)
			}
			products[product.ID.String()] = product.ID
		}
		if err := lockProducts(tx, products); err != nil {
			return err
		}
		for index, item := range req.Items {
			err := ApplyMovement(tx, "IN", MovementRequest{
				receiveUnit: strings.TrimSpace(item.Unit), unitFactor: item.UnitFactor,
				documentID: receiptID, receiptID: receiptID, receiptLine: index + 1,
				SKU: item.SKU, LocationCode: item.LocationCode, Qty: item.Qty,
				LotNo: item.LotNo, MfgDate: item.MfgDate, ExpDate: item.ExpDate,
				SupplierCode: req.SupplierCode, Reference: reference,
				ReasonCode: req.ReasonCode, Note: req.Note, CreatedBy: req.CreatedBy,
			})
			if err != nil {
				return fmt.Errorf("item %d (%s): %w", index+1, item.SKU, err)
			}
		}
		return nil
	})
	return reference, err
}
