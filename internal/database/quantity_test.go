package database

import (
	"easywms-demo-v3/internal/models"
	"easywms-demo-v3/internal/testdb"
	"testing"
)

func TestQuantityMigration(t *testing.T) {
	db := testdb.Open(t)
	old := models.Product{SKU: "OLD", Name: "Legacy", MinStock: 1.5}
	if err := db.Create(&old).Error; err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := installQuantityChecks(db); err != nil {
			t.Fatal(err)
		}
	}
	var saved models.Product
	if err := db.First(&saved, "id=?", old.ID).Error; err != nil || saved.MinStock != 1.5 {
		t.Fatal("legacy value changed", err)
	}
	if err := db.Model(&saved).Update("min_stock", 1.25).Error; err == nil {
		t.Fatal("accepted fractional minimum stock")
	}
	if err := db.Model(&saved).Update("min_stock", 0).Error; err != nil {
		t.Fatal(err)
	}
}
