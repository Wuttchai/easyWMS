package services

import (
	"math"
	"testing"

	"easywms-demo-v3/internal/models"
)

func TestWholeStockNumbers(t *testing.T) {
	for _, n := range []float64{-1, 0.1, 1.5, math.NaN(), math.Inf(1), models.MaxStockQuantity + 1} {
		if models.WholeQuantity(n) || validQuantity(n) {
			t.Errorf("accepted %v", n)
		}
	}
	if !models.WholeQuantity(0) || validQuantity(0) || !validQuantity(1) || !validQuantity(models.MaxStockQuantity) {
		t.Fatal("wrong quantity limits")
	}
}

func TestFractionalDocumentRollsBack(t *testing.T) {
	db, p, a, b := fixture(t)
	for _, typ := range []string{"IN", "OUT"} {
		if err := ApplyMovement(db, typ, MovementRequest{SKU: p.SKU, LocationCode: a.Code, Qty: 0.5}); err == nil {
			t.Fatal("accepted fraction", typ)
		}
	}
	if _, err := ReceiveStock(db, ReceiveRequest{Items: []ReceiveItem{
		{SKU: p.SKU, LocationCode: a.Code, Qty: 3},
		{SKU: p.SKU, LocationCode: b.Code, Qty: 0.25},
	}}); err == nil {
		t.Fatal("accepted fractional receipt")
	}
	var records int64
	if err := db.Model(&models.Inventory{}).Count(&records).Error; err != nil || records != 0 {
		t.Fatal("partial receipt", err, records)
	}
	if err := ApplyMovement(db, "IN", MovementRequest{SKU: p.SKU, LocationCode: a.Code, Qty: 3}); err != nil {
		t.Fatal(err)
	}
	if err := TransferStock(db, TransferRequest{SKU: p.SKU, FromLocation: a.Code, ToLocation: b.Code, Qty: 1.5}); err == nil {
		t.Fatal("fractional transfer")
	}
	if _, err := CreateAdjustment(db, AdjustmentRequest{SKU: p.SKU, LocationCode: a.Code, Direction: "OUT", Qty: 1.5}); err == nil {
		t.Fatal("fractional adjustment")
	}
	if _, err := ApplyStockCount(db, StockCountRequest{SKU: p.SKU, LocationCode: a.Code, CountedQty: 1.5}); err == nil {
		t.Fatal("fractional count")
	}
	if row, err := ApplyStockCount(db, StockCountRequest{SKU: p.SKU, LocationCode: a.Code, CountedQty: 0}); err != nil || row.Difference != -3 {
		t.Fatal("zero count", err)
	}
}
