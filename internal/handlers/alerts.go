package handlers

import "github.com/gin-gonic/gin"

func (h Handler) Alerts(c *gin.Context) {
	var metrics struct {
		Low      int64 `json:"low"`
		Pending  int64 `json:"pending"`
		Expiring int64 `json:"expiring"`
	}
	err := h.DB.Raw(`SELECT
 (SELECT COUNT(DISTINCT document_no) FROM adjustments WHERE status='PENDING') pending,
 (SELECT COUNT(*) FROM inventory_lots WHERE qty>0 AND (exp_date AT TIME ZONE 'Asia/Bangkok')::date <= (now() AT TIME ZONE 'Asia/Bangkok')::date+30) expiring,
 (SELECT COUNT(*) FROM products p LEFT JOIN (SELECT product_id,SUM(qty) qty FROM inventories GROUP BY product_id) i ON i.product_id=p.id WHERE COALESCE(i.qty,0)<=p.min_stock) low`).Scan(&metrics).Error
	if err != nil {
		c.JSON(500, gin.H{"error": "โหลดการแจ้งเตือนไม่สำเร็จ"})
		return
	}
	c.JSON(200, metrics)
}
