package handlers

import (
	"bytes"
	"crypto/sha256"
	"easywms-demo-v3/internal/models"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"io"
	"net/http/httptest"
	"strconv"
)

// Stock and its saved response are committed in the same database transaction.
func (h Handler) Mutation(action string) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := c.GetHeader("Idempotency-Key")
		if _, err := uuid.Parse(key); err != nil {
			c.JSON(400, gin.H{"error": "valid Idempotency-Key UUID is required"})
			return
		}
		body, err := io.ReadAll(io.LimitReader(c.Request.Body, 1024*1024+1))
		if err != nil || len(body) > 1024*1024 {
			c.JSON(400, gin.H{"error": "invalid request body"})
			return
		}
		identity := sha256.Sum256([]byte(c.GetString("user_id") + ":" + key))
		draftID, revision := c.GetHeader("X-Draft-ID"), c.GetHeader("X-Draft-Revision")
		descriptor := c.Request.Method + ":" + c.Request.URL.RequestURI() + ":"
		if draftID != "" {
			descriptor += draftID + ":" + revision + ":"
		}
		fingerprint := sha256.Sum256(append([]byte(descriptor), body...))
		receipt := models.MutationReceipt{ID: hex.EncodeToString(identity[:]), Fingerprint: hex.EncodeToString(fingerprint[:])}
		rejected := errors.New("request rejected")
		err = h.DB.Transaction(func(tx *gorm.DB) error {
			if err := tx.Exec("SELECT pg_advisory_xact_lock(?)", int64(binary.BigEndian.Uint64(identity[:8]))).Error; err != nil {
				return err
			}
			var existing models.MutationReceipt
			err := tx.First(&existing, "id=?", receipt.ID).Error
			if err == nil {
				if existing.Fingerprint != receipt.Fingerprint {
					receipt.Status = 409
					receipt.Body = `{"error":"idempotency key already used for different input"}`
					return rejected
				}
				receipt = existing
				return nil
			}
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			if draftID != "" {
				rev, e := strconv.ParseInt(revision, 10, 64)
				if e != nil || rev < 1 || draftMenu(action) == "" {
					receipt.Status = 400
					receipt.Body = `{"error":"ข้อมูลร่างไม่ถูกต้อง"}`
					return rejected
				}
				removed := tx.Where("id=? AND revision=? AND owner=? AND kind=?", draftID, rev, c.GetString("user_id"), action).Delete(&models.Draft{})
				if removed.Error != nil {
					return removed.Error
				}
				if removed.RowsAffected != 1 {
					receipt.Status = 409
					receipt.Body = `{"error":"ร่างนี้ถูกแก้ไข ลบ หรือบันทึกแล้ว กรุณาตรวจสอบประวัติและเปิดใหม่"}`
					return rejected
				}
			}
			entry, err := startAudit(tx, c, action)
			if err != nil {
				return err
			}
			recorder := httptest.NewRecorder()
			inner, _ := gin.CreateTestContext(recorder)
			inner.Request = c.Request.Clone(c.Request.Context())
			inner.Request.Body = io.NopCloser(bytes.NewReader(body))
			inner.Params = c.Params
			for k, v := range c.Keys {
				inner.Set(k, v)
			}
			handler := h
			handler.DB = tx
			switch action {
			case "order":
				handler.Orders(inner)
			case "receive":
				handler.Receive(inner)
			case "reverse":
				handler.Reverse(inner)
			case "issue":
				handler.Issue(inner)
			case "transfer":
				handler.Transfer(inner)
			case "count":
				handler.StockCount(inner)
			case "adjustment":
				handler.CreateAdjustment(inner)
			case "approve":
				handler.ApproveAdjustment(inner)
			case "reject":
				handler.RejectAdjustment(inner)
			default:
				return errors.New("unknown mutation")
			}
			receipt.Status = recorder.Code
			receipt.Body = recorder.Body.String()
			if receipt.Status >= 400 {
				return rejected
			}
			// Check actual affected rows, including both transfer legs and reversals.
			if codes := c.GetStringSlice("write_warehouses"); len(codes) > 0 && action != "order" {
				var permitted bool
				err := tx.Raw(`SELECT COALESCE(bool_and(COALESCE(l.warehouse_code IN ?,false)),false)
					FROM audit_changes a LEFT JOIN locations l ON l.id=(a.new_data->>'location_id')::uuid
					WHERE a.entry_id=? AND a.resource IN ('inventories','inventory_lots','stock_movements','stock_counts','adjustments')`, codes, entry.ID).Scan(&permitted).Error
				if err != nil {
					return err
				}
				if !permitted {
					receipt.Status = 403
					receipt.Body = `{"error":"ไม่มีสิทธิ์แก้ไขสต็อกในคลังที่เลือก"}`
					return rejected
				}
			}
			var invalidSerial bool
			if err := tx.Raw(`SELECT EXISTS(
			  SELECT 1 FROM products p JOIN inventory_lots l ON l.product_id=p.id
			  WHERE p.serial_tracked AND l.qty>0 GROUP BY p.id,l.lot_no HAVING SUM(l.qty)>1 OR btrim(l.lot_no)=''
			  UNION ALL
			  SELECT 1 FROM products p JOIN inventories i ON i.product_id=p.id
			  WHERE p.serial_tracked AND i.qty<>COALESCE((SELECT SUM(qty) FROM inventory_lots l WHERE l.product_id=p.id AND l.location_id=i.location_id),0)
			)`).Scan(&invalidSerial).Error; err != nil {
				return err
			}
			if invalidSerial {
				receipt.Status = 409
				receipt.Body = `{"error":"สินค้าติดตาม Serial ต้องระบุหมายเลขในช่อง Lot และมีได้หนึ่งชิ้นต่อหมายเลขต่อ SKU"}`
				return rejected
			}
			if action == "order" || action == "issue" || action == "transfer" || action == "approve" || action == "reverse" {
				var blocked bool
				if err := tx.Raw(heldStockSQL).Scan(&blocked).Error; err != nil {
					return err
				}
				if blocked {
					receipt.Status = 409
					receipt.Body = `{"error":"ยอดพร้อมใช้ไม่พอ มีสินค้าจองหรือรอตรวจคุณภาพ"}`
					return rejected
				}
			}
			if err := tx.Model(entry).Update("details", receipt.Body).Error; err != nil {
				return err
			}
			return tx.Create(&receipt).Error
		})
		if err != nil && !errors.Is(err, rejected) {
			c.JSON(500, gin.H{"error": "unable to commit request; retry with the same idempotency key"})
			return
		}
		c.Data(receipt.Status, "application/json; charset=utf-8", []byte(receipt.Body))
	}
}
