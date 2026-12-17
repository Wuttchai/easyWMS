package handlers

import (
	"easywms-demo-v3/internal/auth"
	"easywms-demo-v3/internal/models"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func demoPassword(s string) bool {
	return s == "admin" || s == "admin123" || s == "operator123" || s == "supervisor123"
}

// Only descriptive fields are editable. Codes and links remain stable in historical documents.
func (h Handler) EditMaster(c *gin.Context) {
	var data struct {
		Name, Phone, Address, Email, Role string
		Active                            *bool
		Menus                             []string
		WriteWarehouses                   []string `json:"write_warehouses"`
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil || c.ShouldBindJSON(&data) != nil || strings.TrimSpace(data.Name) == "" {
		c.JSON(400, gin.H{"error": "กรุณาระบุชื่อ"})
		return
	}
	resource := c.Param("resource")
	if c.GetString("role") != "ADMIN" && resource != "suppliers" && resource != "customers" {
		c.JSON(403, gin.H{"error": "permission denied"})
		return
	}
	fields := map[string]any{"name": strings.TrimSpace(data.Name)}
	var model any
	switch resource {
	case "warehouses":
		model = &models.Warehouse{}
		fields["address"] = data.Address
	case "zones":
		model = &models.Zone{}
	case "locations":
		model = &models.Location{}
	case "units":
		model = &models.Unit{}
	case "categories":
		model = &models.ProductCategory{}
	case "storage-types":
		model = &models.StorageType{}
	case "reason-codes":
		model = &models.ReasonCode{}
	case "suppliers", "customers":
		if resource == "suppliers" {
			model = &models.Supplier{}
		} else {
			model = &models.Customer{}
		}
		fields["phone"], fields["email"] = data.Phone, data.Email
	case "employees":
		if data.Active == nil || (data.Role != "ADMIN" && data.Role != "SUPERVISOR" && data.Role != "WAREHOUSE") {
			c.JSON(400, gin.H{"error": "ตรวจสอบสิทธิ์ผู้ใช้"})
			return
		}
		if h.DB.Exec("SELECT pg_advisory_xact_lock(9371043)").Error != nil {
			c.JSON(500, gin.H{"error": "unable to lock accounts"})
			return
		}
		var account, caller models.Employee
		if h.DB.Where("id=? AND active AND role='ADMIN'", c.GetString("user_id")).First(&caller).Error != nil {
			c.JSON(403, gin.H{"error": "permission denied"})
			return
		}
		if h.DB.Clauses(clause.Locking{Strength: "UPDATE"}).First(&account, "id=?", id).Error != nil {
			c.JSON(404, gin.H{"error": "ไม่พบผู้ใช้"})
			return
		}
		changedMenus := false
		if data.Menus != nil && data.Role != "ADMIN" {
			if !validMenus(data.Menus) {
				c.JSON(400, gin.H{"error": "เลือกเมนูที่ถูกต้องอย่างน้อยหนึ่งรายการ"})
				return
			}
			changedMenus = !slices.Equal(data.Menus, account.Menus)
			if changedMenus {
				b, _ := json.Marshal(data.Menus)
				fields["menus"] = string(b)
			}
		} else if data.Role == "ADMIN" || data.Role != account.Role {
			fields["menus"] = nil
		}
		if data.Role == "ADMIN" {
			data.WriteWarehouses = []string{}
		}
		if data.WriteWarehouses != nil && !slices.Equal(data.WriteWarehouses, account.WriteWarehouses) {
			if len(data.WriteWarehouses) > 0 {
				var n int64
				if h.DB.Model(&models.Warehouse{}).Where("code IN ?", data.WriteWarehouses).Count(&n).Error != nil || int(n) != len(data.WriteWarehouses) {
					c.JSON(400, gin.H{"error": "รหัสคลังไม่ถูกต้องหรือซ้ำกัน"})
					return
				}
			}
			b, _ := json.Marshal(data.WriteWarehouses)
			fields["write_warehouses"] = string(b)
			changedMenus = true
		}
		if data.Role != account.Role || *data.Active != account.Active || changedMenus {
			if id == caller.ID || protectLastAdmin(h.DB, account) != nil {
				c.JSON(400, gin.H{"error": "ไม่สามารถเปลี่ยนสิทธิ์ของตัวเองหรือผู้ดูแลคนสุดท้ายได้"})
				return
			}
			fields["session_version"] = account.SessionVersion + 1
		}
		model = &account
		fields["email"], fields["active"], fields["role"] = data.Email, *data.Active, data.Role
	default:
		c.JSON(400, gin.H{"error": "unknown master"})
		return
	}
	result := h.DB.Model(model).Where("id=?", id).Updates(fields)
	if result.Error != nil || result.RowsAffected != 1 {
		c.JSON(400, gin.H{"error": "บันทึกข้อมูลไม่สำเร็จ"})
		return
	}
	c.JSON(200, fields)
}

func startAudit(tx *gorm.DB, c *gin.Context, action string) (*models.AuditEntry, error) {
	entry := &models.AuditEntry{Actor: user(c), ActorID: c.GetString("user_id"), Action: action, Target: c.Request.URL.Path}
	if err := tx.Create(entry).Error; err != nil {
		return nil, err
	}
	return entry, tx.Exec("SELECT set_config('easywms.audit_id',?,true)", strconv.FormatInt(entry.ID, 10)).Error
}

func (h Handler) AuditChanges(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(400, gin.H{"error": "invalid id"})
		return
	}
	var changes []models.AuditChange
	if err := h.DB.Where("entry_id=?", id).Order("id").Offset(historyOffset(c)).Limit(100).Find(&changes).Error; err != nil {
		c.JSON(500, gin.H{"error": "โหลดรายละเอียดไม่ได้"})
		return
	}
	c.JSON(200, changes)
}

// Commit the audit record together with the change. Never log request bodies.
func (h Handler) Audited(fn func(Handler, *gin.Context)) gin.HandlerFunc {
	return func(c *gin.Context) {
		recorder := httptest.NewRecorder()
		inner, _ := gin.CreateTestContext(recorder)
		inner.Request = c.Request
		inner.Params = c.Params
		for k, v := range c.Keys {
			inner.Set(k, v)
		}
		rejected := errors.New("rejected")
		err := h.DB.Transaction(func(tx *gorm.DB) error {
			entry, err := startAudit(tx, c, c.Request.Method)
			if err != nil {
				return err
			}
			scoped := h
			scoped.DB = tx
			fn(scoped, inner)
			if recorder.Code >= 400 {
				return rejected
			}
			var result map[string]any
			_ = json.Unmarshal(recorder.Body.Bytes(), &result)
			for _, key := range []string{"logo", "email", "phone", "address", "password", "password_hash"} {
				delete(result, key)
			}
			details, _ := json.Marshal(result)
			return tx.Model(entry).Update("details", string(details)).Error
		})
		if err != nil && !errors.Is(err, rejected) {
			c.JSON(500, gin.H{"error": "บันทึกไม่สำเร็จ ระบบยกเลิกการเปลี่ยนแปลงแล้ว"})
			return
		}
		c.Data(recorder.Code, "application/json; charset=utf-8", recorder.Body.Bytes())
	}
}

func (h Handler) Password(c *gin.Context) {
	var body struct {
		Current  string `json:"current"`
		Password string `json:"password"`
	}
	if c.ShouldBindJSON(&body) != nil || len(body.Password) < 12 || len(body.Password) > 72 || strings.TrimSpace(body.Password) == "" || demoPassword(body.Password) {
		c.JSON(400, gin.H{"error": "รหัสผ่านใหม่ต้องยาว 12–72 ไบต์และไม่ใช่รหัสตัวอย่าง"})
		return
	}
	target := c.GetString("user_id")
	if c.Param("id") != "" {
		target = c.Param("id")
	}
	id, err := uuid.Parse(target)
	var e models.Employee
	if err != nil || h.DB.Clauses(clause.Locking{Strength: "UPDATE"}).First(&e, "id=?", id).Error != nil {
		c.JSON(404, gin.H{"error": "ไม่พบผู้ใช้"})
		return
	}
	if target == c.GetString("user_id") && !auth.VerifyPassword(e.PasswordHash, body.Current) {
		c.JSON(400, gin.H{"error": "รหัสผ่านปัจจุบันไม่ถูกต้อง"})
		return
	}
	if err := h.DB.Model(&e).Updates(map[string]any{"password_hash": auth.HashPassword(body.Password), "session_version": gorm.Expr("session_version+1")}).Error; err != nil {
		c.JSON(500, gin.H{"error": "เปลี่ยนรหัสผ่านไม่สำเร็จ"})
		return
	}
	c.JSON(200, gin.H{"username": e.Username, "message": "password changed"})
}

func (h Handler) Company(c *gin.Context) {
	var co models.Company
	if c.Request.Method == http.MethodGet {
		err := h.DB.First(&co, "id=1").Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			co.Name = "EasyWMS"
		} else if err != nil {
			c.JSON(500, gin.H{"error": "อ่านข้อมูลบริษัทไม่สำเร็จ"})
			return
		}
	} else {
		if c.ShouldBindJSON(&co) != nil || strings.TrimSpace(co.Name) == "" || len(co.Name) > 500 || len(co.Address) > 2000 || !regexp.MustCompile("^[A-Z0-9_-]{0,12}$").MatchString(co.Prefix) {
			c.JSON(400, gin.H{"error": "กรุณาตรวจชื่อบริษัทและรหัสนำหน้าเอกสาร"})
			return
		}
		if co.Logo != "" {
			prefix, data, ok := strings.Cut(co.Logo, ",")
			raw, err := base64.StdEncoding.DecodeString(data)
			if !ok || err != nil || len(raw) > 256*1024 || (prefix != "data:image/png;base64" && prefix != "data:image/jpeg;base64") || prefix != "data:"+http.DetectContentType(raw)+";base64" {
				c.JSON(400, gin.H{"error": "ใช้รูป PNG หรือ JPEG ไม่เกิน 256 KB"})
				return
			}
		}
		co.ID = 1
		if h.DB.Save(&co).Error != nil {
			c.JSON(500, gin.H{"error": "บันทึกข้อมูลบริษัทไม่สำเร็จ"})
			return
		}
	}
	c.JSON(200, co)
}

func (h Handler) Audit(c *gin.Context) {
	var rows []models.AuditEntry
	q := h.DB.Order("id desc").Limit(100)
	if before, err := strconv.ParseInt(c.Query("before"), 10, 64); err == nil {
		q = q.Where("id < ?", before)
	}
	if err := q.Find(&rows).Error; err != nil {
		c.JSON(500, gin.H{"error": "โหลดประวัติไม่สำเร็จ"})
		return
	}
	c.JSON(200, rows)
}
