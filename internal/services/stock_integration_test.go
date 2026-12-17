package services

import (
	"easywms-demo-v3/internal/models"
	"easywms-demo-v3/internal/testdb"
	"gorm.io/gorm"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func fixture(t *testing.T) (*gorm.DB, models.Product, models.Location, models.Location) {
	t.Helper()
	db := testdb.Open(t)
	p := models.Product{SKU: "SKU-1", Name: "Test", Unit: "PCS"}
	a := models.Location{Code: "A"}
	b := models.Location{Code: "B"}
	for _, row := range []any{&p, &a, &b} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	return db, p, a, b
}
func TestCountDocument(t *testing.T) {
	db, p, a, b := fixture(t)
	other := models.Product{SKU: "SKU-2", Name: "Second", Unit: "PCS"}
	if err := db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	for _, lot := range []string{"L1", "L2"} {
		if err := ApplyMovement(db, "IN", MovementRequest{SKU: p.SKU, LocationCode: a.Code, LotNo: lot, Qty: 4}); err != nil {
			t.Fatal(err)
		}
	}
	zero, four, five := 0.0, 4.0, 5.0
	first := CountItem{SKU: p.SKU, LocationCode: a.Code, LotNo: "L1", CountedQty: &zero, SystemQty: &four}
	doc := CountDocument{Reference: "COUNT-TEST", CreatedBy: "tester", ReasonCode: "CNT"}
	for _, invalid := range []CountItem{
		first,
		{SKU: p.SKU, LocationCode: a.Code, CountedQty: &zero},
		{SKU: p.SKU, LocationCode: a.Code, LotNo: "L2", CountedQty: &zero, SystemQty: &five},
		{SKU: p.SKU, LocationCode: a.Code, LotNo: "missing", CountedQty: &zero},
	} {
		doc.Items = []CountItem{first, invalid}
		if _, err := ApplyCountDocument(db, doc); err == nil {
			t.Fatalf("accepted invalid line %+v", invalid)
		}
	}
	for _, model := range []any{&models.StockCount{}, &models.Adjustment{}} {
		var n int64
		if err := db.Model(model).Count(&n).Error; err != nil || n != 0 {
			t.Fatalf("partial document: %d %v", n, err)
		}
	}
	doc.Items = []CountItem{first,
		{SKU: p.SKU, LocationCode: a.Code, LotNo: "L2", CountedQty: &four},
		{SKU: other.SKU, LocationCode: b.Code, CountedQty: &five}}
	rows, err := ApplyCountDocument(db, doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || rows[0].AdjustmentID == nil || rows[1].AdjustmentID != nil || rows[2].AdjustmentID == nil || rows[2].LineNo != 3 || rows[2].DocumentNo != rows[0].DocumentNo {
		t.Fatalf("bad document: %+v", rows)
	}
	if _, err := ApplyCountDocument(db, doc); err == nil {
		t.Fatal("accepted duplicate document")
	}
	if _, err := ApproveAdjustment(db, *rows[0].AdjustmentID, "admin"); err != nil {
		t.Fatal(err)
	}
	if _, err := RejectAdjustment(db, *rows[2].AdjustmentID, "admin"); err != nil {
		t.Fatal(err)
	}
	var saved []models.StockCount
	if err := db.Order("line_no").Find(&saved).Error; err != nil || len(saved) != 3 || saved[0].Status != "COMPLETED" || saved[1].Status != "COMPLETED" || saved[2].Status != "REJECTED" {
		t.Fatalf("statuses: %+v, %v", saved, err)
	}
	var inv models.Inventory
	if err := db.Where("product_id=?", p.ID).First(&inv).Error; err != nil || inv.Qty != 4 {
		t.Fatalf("inventory: %+v %v", inv, err)
	}
}

func TestReceiveAlternateUnit(t *testing.T) {
	db, p, a, _ := fixture(t)
	if err := db.Create(&models.Unit{Code: "BOX", Name: "Box"}).Error; err != nil {
		t.Fatal(err)
	}
	req := ReceiveRequest{Items: []ReceiveItem{{SKU: p.SKU, LocationCode: a.Code, Qty: 2, Unit: "BOX", LotNo: "L1"}}}
	if _, err := ReceiveStock(db, req); err == nil {
		t.Fatal("accepted unmapped unit")
	}
	if err := db.Create(&models.ProductReceiveUnit{ProductID: p.ID, UnitCode: "BOX", BaseUnit: p.Unit, Factor: 12}).Error; err != nil {
		t.Fatal(err)
	}
	req.Items[0].UnitFactor = 10
	if _, err := ReceiveStock(db, req); err == nil {
		t.Fatal("accepted stale conversion")
	}
	req.Items[0].UnitFactor = 0
	if _, err := ReceiveStock(db, req); err != nil {
		t.Fatal(err)
	}
	var inv models.Inventory
	var lot models.InventoryLot
	var movement models.StockMovement
	for _, row := range []any{&inv, &lot, &movement} {
		if err := db.First(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	if inv.Qty != 24 || lot.Qty != 24 || movement.Qty != 24 || movement.BaseUnit != "PCS" ||
		movement.ReceiveQty != 2 || movement.ReceiveUnit != "BOX" || movement.UnitFactor != 12 {
		t.Fatalf("incorrect conversion: inventory=%v lot=%v movement=%+v", inv.Qty, lot.Qty, movement)
	}
}

func TestTransferOnlyUsesSelectedLot(t *testing.T) {
	db, p, a, b := fixture(t)
	for _, lot := range []string{"A", "B"} {
		if err := ApplyMovement(db, "IN", MovementRequest{SKU: p.SKU, LocationCode: a.Code, Qty: 5, LotNo: lot}); err != nil {
			t.Fatal(err)
		}
	}
	req := TransferDocumentRequest{Items: []TransferItem{{SKU: p.SKU, FromLocation: a.Code, ToLocation: b.Code, Qty: 6, LotNo: "B"}}}
	if _, err := TransferDocument(db, req); err == nil {
		t.Fatal("exceeded selected lot")
	}
	req.Items[0].Qty = 3
	if _, err := TransferDocument(db, req); err != nil {
		t.Fatal(err)
	}
	var lots []models.InventoryLot
	if err := db.Where("location_id=?", b.ID).Find(&lots).Error; err != nil || len(lots) != 1 || lots[0].LotNo != "B" || lots[0].Qty != 3 {
		t.Fatalf("unexpected destination lots %+v: %v", lots, err)
	}
}

func TestTransferPreservesLotsAndExpiry(t *testing.T) {
	db, p, a, b := fixture(t)
	expiry := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := ApplyMovement(db, "IN", MovementRequest{SKU: p.SKU, LocationCode: a.Code, Qty: 10, LotNo: "L1", ExpDate: &expiry}); err != nil {
		t.Fatal(err)
	}
	if err := TransferStock(db, TransferRequest{SKU: p.SKU, FromLocation: a.Code, ToLocation: b.Code, Qty: 4}); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		loc models.Location
		qty float64
	}{{a, 6}, {b, 4}} {
		var inv models.Inventory
		var lot models.InventoryLot
		if err := db.First(&inv, "product_id=? AND location_id=?", p.ID, test.loc.ID).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.First(&lot, "product_id=? AND location_id=?", p.ID, test.loc.ID).Error; err != nil {
			t.Fatal(err)
		}
		if inv.Qty != test.qty || lot.Qty != test.qty || !lot.ExpDate.Equal(expiry) {
			t.Fatalf("inventory/lot mismatch: %+v %+v", inv, lot)
		}
	}
	if err := ApplyMovement(db, "OUT", MovementRequest{SKU: p.SKU, LocationCode: b.Code, Qty: 1}); err == nil {
		t.Fatal("untracked issue consumed tracked lot")
	}
	if err := ApplyMovement(db, "OUT", MovementRequest{SKU: p.SKU, LocationCode: b.Code, Qty: 5, LotNo: "L1"}); err == nil {
		t.Fatal("over-issue succeeded")
	}
	var inv models.Inventory
	db.First(&inv, "product_id=? AND location_id=?", p.ID, b.ID)
	if inv.Qty != 4 {
		t.Fatal("failed request changed stock")
	}
}
func TestAdjustmentDocument(t *testing.T) {
	db, p, a, b := fixture(t)
	second := models.Product{SKU: "SKU-2", Name: "Second", Unit: "PCS"}
	if err := db.Create(&second).Error; err != nil {
		t.Fatal(err)
	}
	req := AdjustmentDocumentRequest{ReasonCode: "DMG", Items: []AdjustmentRequest{
		{SKU: p.SKU, LocationCode: a.Code, Direction: "IN", Qty: 3},
		{SKU: second.SKU, LocationCode: b.Code, Direction: "OUT", Qty: 0},
	}}
	if _, err := CreateAdjustmentDocument(db, req, "operator"); err == nil {
		t.Fatal("invalid second item accepted")
	}
	var count int64
	if err := db.Model(&models.Adjustment{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("partial submission: %d, %v", count, err)
	}
	req.Items[1].Qty = 2
	rows, err := CreateAdjustmentDocument(db, req, "operator")
	if err != nil || len(rows) != 2 || rows[0].DocumentNo == "" || rows[0].DocumentNo != rows[1].DocumentNo ||
		rows[1].LineNo != 2 || rows[1].RequestedBy != "operator" || rows[1].ReasonCode != "DMG" {
		t.Fatalf("unexpected document: %+v, %v", rows, err)
	}
	if _, err := ApproveAdjustment(db, rows[0].ID, "admin"); err != nil {
		t.Fatal(err)
	}
	if err := db.First(&rows[1]).Error; err != nil || rows[1].Status != "PENDING" {
		t.Fatal("approval affected another line", err)
	}
}

func TestTransferDocumentRollsBackAllItems(t *testing.T) {
	db, p, a, b := fixture(t)
	second := models.Product{SKU: "SKU-2", Name: "Second product", Unit: "PCS"}
	if err := db.Create(&second).Error; err != nil {
		t.Fatal(err)
	}
	for _, product := range []models.Product{p, second} {
		if err := ApplyMovement(db, "IN", MovementRequest{
			SKU: product.SKU, LocationCode: a.Code, Qty: 5, LotNo: "L1",
		}); err != nil {
			t.Fatal(err)
		}
	}
	req := TransferDocumentRequest{Items: []TransferItem{
		{SKU: p.SKU, FromLocation: a.Code, ToLocation: b.Code, Qty: 2},
		{SKU: second.SKU, FromLocation: a.Code, ToLocation: b.Code, Qty: 6},
	}}
	if _, err := TransferDocument(db, req); err == nil {
		t.Fatal("expected insufficient stock on the second item")
	}
	var lot models.InventoryLot
	if err := db.First(&lot, "product_id = ? AND location_id = ?", p.ID, a.ID).Error; err != nil || lot.Qty != 5 {
		t.Fatalf("the first item's lot changed after rollback: qty=%v error=%v", lot.Qty, err)
	}
	req.Items[1].Qty = 3
	reference, err := TransferDocument(db, req)
	if err != nil || reference == "" {
		t.Fatalf("transfer did not produce a reference: reference=%q error=%v", reference, err)
	}
	var rows []models.StockMovement
	if err := db.Where("type = ?", "TRANSFER_OUT").Order("qty").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Reference != reference || rows[1].Reference != reference ||
		rows[0].Qty != 2 || rows[1].Qty != 3 {
		t.Fatalf("unexpected transfer movements: %+v", rows)
	}
}

func TestConcurrentIssuesCannotOversell(t *testing.T) {
	db, p, a, _ := fixture(t)
	if err := ApplyMovement(db, "IN", MovementRequest{SKU: p.SKU, LocationCode: a.Code, Qty: 10}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var success atomic.Int32
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ApplyMovement(db, "OUT", MovementRequest{SKU: p.SKU, LocationCode: a.Code, Qty: 1}) == nil {
				success.Add(1)
			}
		}()
	}
	wg.Wait()
	var inv models.Inventory
	db.First(&inv, "product_id=? AND location_id=?", p.ID, a.ID)
	if success.Load() != 10 || inv.Qty != 0 {
		t.Fatalf("success=%d qty=%v", success.Load(), inv.Qty)
	}
}
func TestConcurrentReceiptsCreateOneBalance(t *testing.T) {
	db, p, a, _ := fixture(t)
	var wg sync.WaitGroup
	errs := make(chan error, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- ApplyMovement(db, "IN", MovementRequest{SKU: p.SKU, LocationCode: a.Code, Qty: 1})
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	var inv models.Inventory
	db.First(&inv, "product_id=? AND location_id=?", p.ID, a.ID)
	if inv.Qty != 10 {
		t.Fatal(inv.Qty)
	}
}
func TestApprovalOnceAndStaleCount(t *testing.T) {
	db, p, a, _ := fixture(t)
	if err := ApplyMovement(db, "IN", MovementRequest{SKU: p.SKU, LocationCode: a.Code, Qty: 10}); err != nil {
		t.Fatal(err)
	}
	adj, err := CreateAdjustment(db, AdjustmentRequest{SKU: p.SKU, LocationCode: a.Code, Qty: 2, Direction: "OUT"})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var success atomic.Int32
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := ApproveAdjustment(db, adj.ID, "admin"); err == nil {
				success.Add(1)
			}
		}()
	}
	wg.Wait()
	if success.Load() != 1 {
		t.Fatal("approval repeated", success.Load())
	}
	count, err := ApplyStockCount(db, StockCountRequest{SKU: p.SKU, LocationCode: a.Code, CountedQty: 7})
	if err != nil {
		t.Fatal(err)
	}
	if err := ApplyMovement(db, "IN", MovementRequest{SKU: p.SKU, LocationCode: a.Code, Qty: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := ApproveAdjustment(db, *count.AdjustmentID, "admin"); err == nil {
		t.Fatal("stale count was approved")
	}
}
