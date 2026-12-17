package handlers

import (
	"github.com/gin-gonic/gin"
	"time"
)

// Pool locations so internal transfers cannot rejuvenate old stock. Allocate the
// current lot balance to the newest unreversed receipts first (assumed FIFO).
const agingSQL = `
WITH total AS (
 SELECT product_id,SUM(qty) AS qty FROM inventories GROUP BY product_id
), lots AS (
 SELECT product_id,lot_no,SUM(qty) AS qty FROM inventory_lots WHERE qty>0 GROUP BY product_id,lot_no
), balances AS (
 SELECT * FROM lots UNION ALL
 SELECT t.product_id,'' AS lot_no,t.qty-COALESCE(SUM(l.qty),0)
 FROM total t LEFT JOIN lots l USING(product_id) GROUP BY t.product_id,t.qty
), events AS (
 SELECT product_id,COALESCE(lot_no,'') AS lot_no,type,qty,created_at,id,reference,
 (created_at AT TIME ZONE 'Asia/Bangkok')::date AS day
 FROM stock_movements WHERE type IN ('IN','OUT','ADJUST_IN') AND COALESCE(reversed_by,'')=''
), layers AS (
 SELECT *,COALESCE(SUM(qty) OVER(PARTITION BY product_id,lot_no ORDER BY created_at DESC,id DESC
 ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING),0) AS newer
 FROM events WHERE type IN ('IN','ADJUST_IN')
), allocated AS (
 SELECT b.product_id,b.lot_no,b.qty,
 CASE WHEN l.type='IN' AND COALESCE(l.reference,'')<>'OPENING' THEN ?::date-l.day END AS days,
 LEAST(l.qty,GREATEST(b.qty-l.newer,0)) AS amount
 FROM balances b LEFT JOIN layers l USING(product_id,lot_no) WHERE b.qty>0
), age AS (
 SELECT product_id,lot_no,qty,
 COALESCE(SUM(amount) FILTER(WHERE days BETWEEN 0 AND 30),0) AS d30,
 COALESCE(SUM(amount) FILTER(WHERE days BETWEEN 31 AND 60),0) AS d60,
 COALESCE(SUM(amount) FILTER(WHERE days BETWEEN 61 AND 90),0) AS d90,
 COALESCE(SUM(amount) FILTER(WHERE days>90),0) AS older,
 GREATEST(qty-COALESCE(SUM(amount) FILTER(WHERE days>=0),0),0) AS unknown
 FROM allocated GROUP BY product_id,lot_no,qty
), activity AS (
 SELECT product_id,MAX(day) FILTER(WHERE type='OUT') AS issued,
 MIN(day) FILTER(WHERE type IN ('IN','ADJUST_IN')) AS first_seen,
 COUNT(*) FILTER(WHERE type='OUT' AND day BETWEEN ?::date-29 AND ?::date) AS issues
 FROM events GROUP BY product_id
)
SELECT p.sku,p.name,p.unit,p.min_stock,a.*,t.qty AS total,
 COALESCE(s.issued::text,'') AS issued,?::date-COALESCE(s.issued,s.first_seen) AS idle,
 COALESCE(s.issues,0) AS issues
 FROM age a JOIN products p ON p.id=a.product_id JOIN total t ON t.product_id=p.id
 LEFT JOIN activity s ON s.product_id=p.id ORDER BY p.sku,a.lot_no`

func (h Handler) Overview(c *gin.Context) {
	today := time.Now().In(time.FixedZone("ICT", 7*3600)).Format("2006-01-02")
	var rows []map[string]any
	var metrics struct {
		Receipts    int64 `json:"receipts"`
		Issues      int64 `json:"issues"`
		PendingDocs int64 `json:"pending_docs"`
		Pending     int64 `json:"pending"`
		Expiring    int64 `json:"expiring"`
		Low         int64 `json:"low"`
	}
	if err := h.DB.Raw(agingSQL, today, today, today, today).Scan(&rows).Error; err != nil {
		c.JSON(500, gin.H{"error": "ไม่สามารถคำนวณอายุสต็อกได้"})
		return
	}
	err := h.DB.Raw(`SELECT
 COUNT(DISTINCT COALESCE(NULLIF(document_id,''),NULLIF(receipt_id,''),id::text)) FILTER(WHERE type='IN') receipts,
 COUNT(DISTINCT COALESCE(NULLIF(document_id,''),id::text)) FILTER(WHERE type='OUT') issues,
 (SELECT COUNT(*) FROM adjustments WHERE status='PENDING') pending,
 (SELECT COUNT(DISTINCT document_no) FROM adjustments WHERE status='PENDING') pending_docs,
 (SELECT COUNT(*) FROM inventory_lots WHERE qty>0 AND (exp_date AT TIME ZONE 'Asia/Bangkok')::date<=?::date+30) expiring,
 (SELECT COUNT(*) FROM products p LEFT JOIN (SELECT product_id,SUM(qty) qty FROM inventories GROUP BY product_id) i ON i.product_id=p.id WHERE COALESCE(i.qty,0)<=p.min_stock) low
 FROM stock_movements WHERE (created_at AT TIME ZONE 'Asia/Bangkok')::date BETWEEN ?::date-29 AND ?::date AND COALESCE(reversed_by,'')=''`, today, today, today).Scan(&metrics).Error
	if err != nil {
		c.JSON(500, gin.H{"error": "โหลดภาพรวมไม่สำเร็จ"})
		return
	}
	c.JSON(200, gin.H{"as_of": today, "metrics": metrics, "rows": rows})
}
