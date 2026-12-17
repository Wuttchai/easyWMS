package handlers

import (
	"easywms-demo-v3/internal/models"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm/clause"
	"strings"
)

func (h Handler) SetCost(c *gin.Context) {
	var req struct {
		SKU    string
		Satang *int64
	}
	var p models.Product
	if c.ShouldBindJSON(&req) != nil || req.Satang == nil || *req.Satang < 0 || *req.Satang > models.MaxStockQuantity || h.DB.First(&p, "sku=?", strings.TrimSpace(req.SKU)).Error != nil {
		c.JSON(400, gin.H{"error": "ตรวจสอบ SKU และต้นทุนต่อหน่วย"})
		return
	}
	row := models.StandardCost{ProductID: p.ID, Satang: *req.Satang}
	if h.DB.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error != nil {
		c.JSON(500, gin.H{"error": "บันทึกต้นทุนไม่ได้"})
		return
	}
	c.JSON(200, row)
}

func (h Handler) Insights(c *gin.Context) {
	var days, top []map[string]any
	var summary struct {
		Amount  string `json:"amount"`
		Unknown int64  `json:"unknown"`
		Empty   int64  `json:"empty"`
	}
	fail := func() { c.JSON(500, gin.H{"error": "โหลดรายงานไม่ได้"}) }
	if h.DB.Raw(`WITH balances AS (SELECT product_id,SUM(qty) qty FROM inventories GROUP BY product_id)
 SELECT (COALESCE(SUM(b.qty::numeric*c.satang),0)/100)::numeric(40,2)::text amount,
 COUNT(*) FILTER(WHERE b.qty>0 AND c.product_id IS NULL) AS unknown,
 COUNT(*) FILTER(WHERE COALESCE(b.qty,0)=0) AS empty
 FROM products p LEFT JOIN balances b ON p.id=b.product_id LEFT JOIN standard_costs c ON c.product_id=p.id`).Scan(&summary).Error != nil {
		fail()
		return
	}
	if h.DB.Raw(`WITH dates AS (SELECT (now() AT TIME ZONE 'Asia/Bangkok')::date-g AS day FROM generate_series(0,29) AS g),
 docs AS (SELECT DISTINCT (created_at AT TIME ZONE 'Asia/Bangkok')::date AS day,type,COALESCE(NULLIF(document_id,''),NULLIF(receipt_id,''),id::text)
 FROM stock_movements WHERE type IN ('IN','OUT') AND COALESCE(reversed_by,'')='' AND created_at>=now()-interval '31 days')
 SELECT dates.day::text AS day,COUNT(*) FILTER(WHERE type='IN') AS receipts,COUNT(*) FILTER(WHERE type='OUT') AS issues
 FROM dates LEFT JOIN docs USING(day) GROUP BY dates.day ORDER BY dates.day`).Scan(&days).Error != nil {
		fail()
		return
	}
	if h.DB.Raw(`SELECT p.sku,COUNT(DISTINCT COALESCE(NULLIF(m.document_id,''),m.id::text)) AS frequency
 FROM stock_movements m JOIN products p ON p.id=m.product_id WHERE m.type='OUT' AND COALESCE(m.reversed_by,'')=''
 AND (m.created_at AT TIME ZONE 'Asia/Bangkok')::date BETWEEN (now() AT TIME ZONE 'Asia/Bangkok')::date-29 AND (now() AT TIME ZONE 'Asia/Bangkok')::date
 GROUP BY p.sku ORDER BY frequency DESC,p.sku LIMIT 5`).Scan(&top).Error != nil {
		fail()
		return
	}
	c.JSON(200, gin.H{"summary": summary, "days": days, "top": top})
}
