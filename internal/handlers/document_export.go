package handlers

import (
	"easywms-demo-v3/internal/models"
	"github.com/gin-gonic/gin"
	"strconv"
	"time"
)

func historyLimit(c *gin.Context, n int) int {
	if c.Query("export") == "xlsx" {
		return -1
	}
	// The UI fetches one extra document to detect a following page.
	if c.Query("limit") == "101" {
		return 101
	}
	if c.Query("limit") == "301" && n == 300 {
		return 301
	}
	return n
}

func exportHistory(c *gin.Context, data any) bool {
	if c.Query("export") != "xlsx" {
		return false
	}
	headers := []string{"วันที่ (ไทย)", "เอกสาร", "ประเภท", "SKU", "สินค้า", "Location", "Lot", "จำนวน", "หน่วย", "เหตุผล", "ผู้ทำรายการ", "สถานะ", "หมายเหตุ", "ผู้ตรวจสอบ / กลับรายการ", "คู่ค้า", "ยอดระบบ", "ผลต่าง"}
	rows := [][]string{}
	date := func(t time.Time) string { return t.In(time.FixedZone("ICT", 7*3600)).Format("2006-01-02 15:04:05") }
	num := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	switch items := data.(type) {
	case []models.StockMovement:
		for _, x := range items {
			status := "บันทึกแล้ว"
			if x.ReversedBy != "" {
				status = "กลับรายการ " + x.ReversedBy
			}
			rows = append(rows, []string{date(x.CreatedAt), x.Reference, x.Type, x.Product.SKU, x.Product.Name, x.Location.Code, x.LotNo, num(x.Qty), x.Product.Unit, x.ReasonCode, x.CreatedBy, status, x.Note, x.ReversalUser, x.SupplierName + x.CustomerName})
		}
	case []models.Adjustment:
		for _, x := range items {
			rows = append(rows, []string{date(x.CreatedAt), x.DocumentNo, x.Direction, x.Product.SKU, x.Product.Name, x.Location.Code, x.LotNo, num(x.Qty), x.Product.Unit, x.ReasonCode, x.RequestedBy, x.Status, x.Note, x.ApprovedBy})
		}
	case []models.StockCount:
		for _, x := range items {
			reviewer := ""
			if x.Review != nil {
				reviewer = x.Review.ApprovedBy
			}
			rows = append(rows, []string{date(x.CreatedAt), x.DocumentNo, "COUNT", x.Product.SKU, x.Product.Name, x.Location.Code, x.LotNo, num(x.CountedQty), x.Unit, x.ReasonCode, x.CreatedBy, x.Status, "", reviewer, "", num(x.SystemQty), num(x.Difference)})
		}
	}
	book, err := excelWorkbook("Documents", headers, rows, 7)
	if err != nil {
		c.JSON(500, gin.H{"error": "สร้างไฟล์ Excel ไม่สำเร็จ"})
		return true
	}
	c.Header("Content-Disposition", "attachment; filename=documents.xlsx")
	c.Data(200, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", book)
	return true
}
