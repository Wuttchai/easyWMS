package handlers

import (
	"easywms-demo-v3/internal/models"
	"encoding/json"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"slices"
	"strings"
)

func draftMenu(kind string) string {
	switch kind {
	case "receive", "issue", "transfer", "adjustment":
		return kind
	case "count":
		return "stockcount"
	}
	return ""
}

func (h Handler) Drafts(c *gin.Context) {
	kind := c.Param("kind")
	owner := c.GetString("user_id")
	menu := draftMenu(kind)
	if owner == "" || menu == "" || !slices.Contains(c.MustGet("menus").([]string), menu) {
		c.JSON(403, gin.H{"error": "ไม่มีสิทธิ์เปิดร่างนี้"})
		return
	}
	id := c.Query("id")
	q := h.DB.Where("owner=? AND kind=?", owner, kind)
	fail := func() {
		c.JSON(500, gin.H{"error": "ติดต่อฐานข้อมูลร่างไม่ได้"})
	}
	conflict := func() {
		c.JSON(409, gin.H{"error": "ร่างถูกแก้ไขหรือลบแล้ว กรุณาเปิดรายการร่างใหม่"})
	}
	if id != "" {
		if _, err := uuid.Parse(id); err != nil {
			c.JSON(400, gin.H{"error": "รหัสร่างไม่ถูกต้อง"})
			return
		}
		q = q.Where("id=?", id)
	}
	if c.Request.Method == "GET" {
		var rows []models.Draft
		if id == "" {
			q = q.Omit("Payload")
		}
		if q.Order("updated_at DESC").Find(&rows).Error != nil {
			fail()
			return
		}
		c.JSON(200, rows)
		return
	}
	var in struct {
		Revision       int64
		Title, Payload string
		Remove         bool
	}
	if c.ShouldBindJSON(&in) != nil || (id != "" && in.Revision < 1) {
		c.JSON(400, gin.H{"error": "ข้อมูลร่างไม่ถูกต้อง"})
		return
	}
	if in.Remove && id != "" {
		r := q.Where("revision=?", in.Revision).Delete(&models.Draft{})
		if r.Error != nil {
			fail()
			return
		}
		if r.RowsAffected == 0 {
			conflict()
			return
		}
		c.JSON(200, gin.H{"removed": true})
		return
	}
	var body struct {
		Fields map[string]string
		Lines  []json.RawMessage
	}
	if in.Remove || len(in.Payload) > 2<<20 || json.Unmarshal([]byte(in.Payload), &body) != nil || body.Fields == nil || body.Lines == nil || len([]rune(in.Title)) > 120 {
		c.JSON(400, gin.H{"error": "ข้อมูลร่างไม่ครบหรือเกิน 2 MB"})
		return
	}
	row := models.Draft{Owner: owner, Kind: kind, Title: strings.TrimSpace(in.Title), Payload: in.Payload, ID: id, Revision: 1}
	if id == "" {
		row.ID = uuid.NewString()
		if h.DB.Create(&row).Error != nil {
			fail()
			return
		}
	} else {
		row.Revision = in.Revision + 1
		r := q.Model(&models.Draft{}).Where("revision=?", in.Revision).Select("Title", "Payload", "Revision", "UpdatedAt").Updates(&row)
		if r.Error != nil {
			fail()
			return
		}
		if r.RowsAffected == 0 {
			conflict()
			return
		}
	}
	c.JSON(200, gin.H{"id": row.ID, "revision": row.Revision})
}
