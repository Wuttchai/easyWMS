package services

import (
	"easywms-demo-v3/internal/models"
	"testing"
	"time"
)

func TestLotAdjustmentAndCount(t *testing.T) {
	db, p, a, _ := fixture(t)
	expiry := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := ApplyMovement(db, "IN", MovementRequest{SKU: p.SKU, LocationCode: a.Code, Qty: 10, LotNo: "L1", ExpDate: &expiry}); err != nil {
		t.Fatal(err)
	}
	check := func(qty float64) {
		t.Helper()
		var inv models.Inventory
		var lot models.InventoryLot
		if err := db.First(&inv, "product_id=? AND location_id=?", p.ID, a.ID).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.First(&lot, "product_id=? AND location_id=? AND lot_no=?", p.ID, a.ID, "L1").Error; err != nil {
			t.Fatal(err)
		}
		if inv.Qty != qty || lot.Qty != qty || lot.ExpDate == nil || !lot.ExpDate.Equal(expiry) {
			t.Fatalf("qty=%v inv=%+v lot=%+v", qty, inv, lot)
		}
	}
	adj, err := CreateAdjustment(db, AdjustmentRequest{SKU: p.SKU, LocationCode: a.Code, LotNo: "L1", Qty: 3, Direction: "OUT"})
	if err != nil {
		t.Fatal(err)
	}
	check(10)
	if _, err = ApproveAdjustment(db, adj.ID, "supervisor"); err != nil {
		t.Fatal(err)
	}
	check(7)
	var movement models.StockMovement
	if err = db.Where("reference=?", adj.DocumentNo).First(&movement).Error; err != nil {
		t.Fatal(err)
	}
	if movement.LotNo != "L1" || movement.Qty != 3 {
		t.Fatalf("missing lot audit: %+v", movement)
	}
	if _, err = ApproveAdjustment(db, adj.ID, "supervisor"); err == nil {
		t.Fatal("approved twice")
	}
	if _, err = ApplyStockCount(db, StockCountRequest{SKU: p.SKU, LocationCode: a.Code, CountedQty: 5}); err == nil {
		t.Fatal("ambiguous total count accepted")
	}
	count, err := ApplyStockCount(db, StockCountRequest{SKU: p.SKU, LocationCode: a.Code, LotNo: "L1", CountedQty: 5})
	if err != nil {
		t.Fatal(err)
	}
	check(7)
	if count.SystemQty != 7 || count.LotNo != "L1" {
		t.Fatalf("wrong count: %+v", count)
	}
	if _, err = ApproveAdjustment(db, *count.AdjustmentID, "supervisor"); err != nil {
		t.Fatal(err)
	}
	check(5)
	count, err = ApplyStockCount(db, StockCountRequest{SKU: p.SKU, LocationCode: a.Code, LotNo: "L1", CountedQty: 0})
	if err != nil {
		t.Fatal(err)
	}
	if err = ApplyMovement(db, "OUT", MovementRequest{SKU: p.SKU, LocationCode: a.Code, LotNo: "L1", Qty: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err = ApproveAdjustment(db, *count.AdjustmentID, "supervisor"); err == nil {
		t.Fatal("stale lot count approved")
	}
	check(4)
	adj, err = CreateAdjustment(db, AdjustmentRequest{SKU: p.SKU, LocationCode: a.Code, LotNo: "L1", Qty: 5, Direction: "OUT"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = ApproveAdjustment(db, adj.ID, "supervisor"); err == nil {
		t.Fatal("over-adjustment accepted")
	}
	check(4)
	adj, err = CreateAdjustment(db, AdjustmentRequest{SKU: p.SKU, LocationCode: a.Code, LotNo: "L1", Qty: 2, Direction: "IN"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = ApproveAdjustment(db, adj.ID, "supervisor"); err != nil {
		t.Fatal(err)
	}
	check(6)
	if _, err = CreateAdjustment(db, AdjustmentRequest{SKU: p.SKU, LocationCode: a.Code, LotNo: "UNKNOWN", Qty: 1, Direction: "IN"}); err == nil {
		t.Fatal("unknown lot accepted")
	}
}
