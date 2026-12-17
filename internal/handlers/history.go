package handlers

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"strconv"
	"strings"
	"time"
)

func historyOffset(c *gin.Context) int {
	n, err := strconv.Atoi(c.Query("offset"))
	if err != nil || n < 0 {
		return 0
	}
	return n
}
func historyFilter(q *gorm.DB, c *gin.Context, ref string) *gorm.DB {
	for _, bound := range []string{"from", "to"} {
		if v := c.Query(bound); v != "" {
			day, err := time.ParseInLocation("2006-01-02", v, time.FixedZone("ICT", 7*3600))
			if err != nil {
				return q.Where("FALSE")
			}
			if bound == "from" {
				q = q.Where("created_at >= ?", day)
			} else {
				q = q.Where("created_at < ?", day.AddDate(0, 0, 1))
			}
		}
	}
	if term := strings.TrimSpace(c.Query("q")); term != "" {
		pattern := "%" + strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_").Replace(term) + "%"
		q = q.Where("("+ref+" ILIKE ? OR lot_no ILIKE ? OR product_id IN (SELECT id FROM products WHERE sku ILIKE ? OR name ILIKE ? OR barcode ILIKE ?) OR location_id IN (SELECT id FROM locations WHERE code ILIKE ?))", pattern, pattern, pattern, pattern, pattern, pattern)
	}
	return q
}
func (h Handler) StockCard(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(400, gin.H{"error": "invalid product"})
		return
	}
	var rows []map[string]any
	err = h.DB.Raw(`SELECT m.created_at,m.reference,m.type,m.lot_no,m.qty,m.created_by,l.code,
 COALESCE(i.qty,0) - COALESCE(SUM(CASE WHEN m.type IN ('OUT','ADJUST_OUT','TRANSFER_OUT','REV_OUT') THEN -m.qty ELSE m.qty END)
 OVER (PARTITION BY m.location_id ORDER BY m.created_at DESC,m.id DESC ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING),0) AS balance
 FROM stock_movements m JOIN locations l ON l.id=m.location_id
 LEFT JOIN inventories i ON i.location_id=m.location_id AND i.product_id=m.product_id
 WHERE m.product_id=? ORDER BY m.created_at DESC,m.id DESC LIMIT 300 OFFSET ?`, id, historyOffset(c)).Scan(&rows).Error
	if err != nil {
		c.JSON(500, gin.H{"error": "โหลด Stock Card ไม่สำเร็จ"})
		return
	}
	c.JSON(200, rows)
}
