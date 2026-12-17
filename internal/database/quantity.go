package database

import (
	"fmt"
	"strings"

	"easywms-demo-v3/internal/models"
	"gorm.io/gorm"
)

// PostgreSQL numeric columns retain historical values without rounding.
// NOT VALID enforces the rule on new writes without rewriting old documents.
func installQuantityChecks(db *gorm.DB) error {
	for _, spec := range []struct {
		table   string
		columns []string
	}{
		{"products", []string{"min_stock"}},
		{"product_receive_units", []string{"factor"}},
		{"inventories", []string{"qty"}},
		{"inventory_lots", []string{"qty"}},
		{"stock_movements", []string{"qty", "receive_qty", "unit_factor"}},
		{"stock_counts", []string{"system_qty", "counted_qty", "difference"}},
		{"adjustments", []string{"qty"}},
	} {
		name := "ck_" + spec.table + "_whole_qty"
		if db.Migrator().HasConstraint(spec.table, name) {
			continue
		}
		var checks []string
		for _, col := range spec.columns {
			min := 0
			if col == "difference" {
				min = -models.MaxStockQuantity
			}
			checks = append(checks, fmt.Sprintf("(%[1]s = trunc(%[1]s) AND %[1]s BETWEEN %[2]d AND %[3]d)", col, min, models.MaxStockQuantity))
		}
		stmt := fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT %s CHECK (%s) NOT VALID", spec.table, name, strings.Join(checks, " AND "))
		if err := db.Exec(stmt).Error; err != nil {
			return err
		}
	}
	return nil
}
