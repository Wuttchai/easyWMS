package services

import (
	"easywms-demo-v3/internal/models"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func TransferDocument(db *gorm.DB, req TransferDocumentRequest) (string, error) {
	if len(req.Items) == 0 {
		return "", errors.New("at least one transfer item is required")
	}
	reference := strings.TrimSpace(req.Reference)
	if reference == "" {
		var err error
		reference, err = documentNumber(db, "TRF")
		if err != nil {
			return "", err
		}
	}
	documentID := uuid.NewString()
	err := db.Transaction(func(tx *gorm.DB) error {
		products := make(map[string]uuid.UUID)
		for index, item := range req.Items {
			product, _, err := findProductLocation(tx, item.SKU, item.FromLocation)
			if err != nil {
				return fmt.Errorf("item %d (%s): %w", index+1, item.SKU, err)
			}
			products[product.ID.String()] = product.ID
		}
		if err := lockProducts(tx, products); err != nil {
			return err
		}
		for index, item := range req.Items {
			err := TransferStock(tx, TransferRequest{
				LotNo: item.LotNo, documentID: documentID, SKU: item.SKU, FromLocation: item.FromLocation, ToLocation: item.ToLocation, Qty: item.Qty,
				Reference: reference, ReasonCode: req.ReasonCode, Note: req.Note, CreatedBy: req.CreatedBy,
			})
			if err != nil {
				return fmt.Errorf("item %d (%s): %w", index+1, item.SKU, err)
			}
		}
		return nil
	})
	return reference, err
}

func TransferStock(db *gorm.DB, req TransferRequest) error {
	if !validQuantity(req.Qty) {
		return errors.New("จำนวนสินค้าต้องเป็นจำนวนเต็มตั้งแต่ 1 ขึ้นไป")
	}
	if req.FromLocation == req.ToLocation {
		return errors.New("source and destination must differ")
	}
	return db.Transaction(func(tx *gorm.DB) error {
		p, from, err := findProductLocation(tx, req.SKU, req.FromLocation)
		if err != nil {
			return err
		}
		var to models.Location
		if err := tx.Where("code=?", req.ToLocation).First(&to).Error; err != nil {
			return errors.New("destination not found")
		}
		if err := lockProduct(tx, p.ID); err != nil {
			return err
		}
		a, err := getInventoryForUpdate(tx, p.ID, from.ID)
		if err != nil {
			return err
		}
		if a.Qty < req.Qty {
			return errors.New("insufficient stock")
		}
		if _, err := untrackedStock(tx, a); err != nil {
			return err
		}
		b, err := getInventoryForUpdate(tx, p.ID, to.ID)
		if err != nil {
			return err
		}
		if _, err := untrackedStock(tx, b); err != nil {
			return err
		}
		if req.Qty > models.MaxStockQuantity-b.Qty {
			return errors.New("ยอดปลายทางเกินขอบเขตจำนวนเต็มที่รองรับ")
		}
		if err := transferLots(tx, p.ID, from.ID, to.ID, req.Qty, req.Reference, req.ReasonCode, req.CreatedBy, req.documentID, req.LotNo); err != nil {
			return err
		}
		a.Qty -= req.Qty
		b.Qty += req.Qty
		if err := tx.Save(a).Error; err != nil {
			return err
		}
		if err := tx.Save(b).Error; err != nil {
			return err
		}
		return nil
	})
}
