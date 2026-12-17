package handlers

import (
	"easywms-demo-v3/internal/models"
	"encoding/csv"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"io"

	"net/http"
	"strconv"
	"strings"
)

// Validate the whole file before writing; database failures roll back every row.
func (h Handler) ImportProductsCSV(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 5<<20)
	f, header, err := c.Request.FormFile("file")
	if c.Request.MultipartForm != nil {
		defer c.Request.MultipartForm.RemoveAll()
	}
	if err != nil {
		c.JSON(400, gin.H{"error": "CSV file is required (maximum 5 MiB)"})
		return
	}
	defer f.Close()
	columns := map[string]bool{}
	var input io.Reader = f
	if strings.HasSuffix(strings.ToLower(header.Filename), ".xlsx") {
		input, err = productSheet(f, header.Size)
		if err != nil {
			c.JSON(400, gin.H{"error": err.Error()})
			return
		}
	}
	rows, err := parseProductsCSV(input, columns)
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	err = h.DB.Transaction(func(tx *gorm.DB) error {
		if err := lockCatalog(tx); err != nil {
			return err
		}
		for _, p := range rows {
			var old models.Product
			err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("sku=?", p.SKU).First(&old).Error
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			if err == nil {
				p.ID, p.CreatedAt = old.ID, old.CreatedAt
				p.SerialTracked = old.SerialTracked
				if !columns["max_stock"] {
					p.MaxStock = old.MaxStock
				}
				if !columns["unit"] {
					p.Unit = old.Unit
				}
				if !columns["barcode"] {
					p.Barcode = old.Barcode
				}
				if !columns["category_code"] {
					p.CategoryCode = old.CategoryCode
				}
				if !columns["storage_type"] {
					p.StorageType = old.StorageType
				}
				if !columns["min_stock"] {
					p.MinStock = old.MinStock
				}
				if err := checkUnit(tx, old, p); err != nil {
					return err
				}
			}
			if p.MaxStock > 0 && p.MinStock > p.MaxStock {
				return catalogError("ยอดขั้นต่ำเกินยอดสูงสุด")
			}
			if err := checkCodes(tx, p); err != nil {
				return err
			}
			if err := tx.Omit(clause.Associations).Save(&p).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		var invalid catalogError
		if errors.As(err, &invalid) {
			c.JSON(400, gin.H{"error": invalid.Error()})
			return
		}
		c.JSON(500, gin.H{"error": "import failed; no products were changed"})
		return
	}
	c.JSON(200, gin.H{"message": "import completed", "rows": len(rows)})
}

func readProductsCSV(input io.Reader) ([]models.Product, error) {
	return parseProductsCSV(input, map[string]bool{})
}
func parseProductsCSV(input io.Reader, columns map[string]bool) ([]models.Product, error) {
	r := csv.NewReader(input)
	header, err := r.Read()
	if err != nil {
		return nil, errors.New("invalid CSV header")
	}
	indexes := map[string]int{}
	for i, value := range header {
		key := strings.TrimSpace(strings.TrimPrefix(value, "\ufeff"))
		if _, duplicate := indexes[key]; duplicate {
			return nil, fmt.Errorf("duplicate CSV column: %s", key)
		}
		indexes[key] = i
		columns[key] = true
	}
	for _, key := range []string{"sku", "name"} {
		if _, ok := indexes[key]; !ok {
			return nil, fmt.Errorf("required CSV column: %s", key)
		}
	}
	rows := []models.Product{}
	seen := map[string]bool{}
	for line := 2; ; line++ {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("CSV row %d: invalid column count or quoting", line)
		}
		if len(rows) >= 10000 {
			return nil, errors.New("CSV supports at most 10000 products")
		}
		get := func(key string) string {
			if i, ok := indexes[key]; ok {
				return strings.TrimSpace(rec[i])
			}
			return ""
		}
		p := models.Product{SKU: get("sku"), Name: get("name"), Barcode: get("barcode"), Unit: get("unit"), CategoryCode: get("category_code"), StorageType: get("storage_type")}
		if p.SKU == "" || p.Name == "" {
			return nil, fmt.Errorf("CSV row %d: sku and name are required", line)
		}
		if seen[p.SKU] {
			return nil, fmt.Errorf("CSV row %d: duplicate SKU %s", line, p.SKU)
		}
		seen[p.SKU] = true
		if raw := get("max_stock"); raw != "" {
			p.MaxStock, err = strconv.ParseFloat(raw, 64)
			if err != nil || !models.WholeQuantity(p.MaxStock) {
				return nil, fmt.Errorf("row %d: max_stock ต้องเป็นจำนวนเต็มตั้งแต่ 0 ขึ้นไป", line)
			}
		}
		if raw := get("min_stock"); raw != "" {
			p.MinStock, err = strconv.ParseFloat(raw, 64)
			if err != nil || !models.WholeQuantity(p.MinStock) {
				return nil, fmt.Errorf("CSV row %d: min_stock ต้องเป็นจำนวนเต็มตั้งแต่ 0 ขึ้นไป", line)
			}
		}
		if p.Unit == "" {
			p.Unit = "PCS"
		}
		rows = append(rows, p)
	}
	if len(rows) == 0 {
		return nil, errors.New("CSV contains no products")
	}
	return rows, nil
}
