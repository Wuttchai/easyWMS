package handlers

import (
	"github.com/gin-gonic/gin"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const appVersion = "3.1.0-rc1"

// This is the time of the newest archive with a checksum sidecar. Only
// Restore-Test verifies that the archive can be used to rebuild the database.
func lastBackup(directory string) string {
	var newest time.Time
	entries, err := os.ReadDir(directory)
	if err != nil {
		return ""
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), "easywms-") || !strings.HasSuffix(entry.Name(), ".dump.sha256") || !entry.Type().IsRegular() {
			continue
		}
		info, e := entry.Info()
		if e != nil || info.Size() != 64 || !info.ModTime().After(newest) {
			continue
		}
		archive, e := os.Lstat(filepath.Join(directory, strings.TrimSuffix(entry.Name(), ".sha256")))
		if e == nil && archive.Mode().IsRegular() && archive.Size() > 0 {
			newest = info.ModTime()
		}
	}
	if newest.IsZero() {
		return ""
	}
	return newest.UTC().Format(time.RFC3339)
}

func (h Handler) SystemStatus(c *gin.Context) {
	var db struct {
		Size    string `json:"size"`
		Version string `json:"version"`
	}
	if h.DB.Raw("SELECT pg_size_pretty(pg_database_size(current_database())) AS size, current_setting('server_version') AS version").Scan(&db).Error != nil {
		c.JSON(503, gin.H{"error": "อ่านสถานะ PostgreSQL ไม่สำเร็จ"})
		return
	}
	today := time.Now().In(time.FixedZone("ICT", 7*3600)).Format("2006-01-02")
	until := os.Getenv("LICENSE_UNTIL")
	status := "ไม่กำหนดวันหมดอายุ"
	if until != "" {
		end, err := time.Parse("2006-01-02", until)
		now, _ := time.Parse("2006-01-02", today)
		switch {
		case err != nil:
			status = "รูปแบบวันหมดอายุไม่ถูกต้อง"
		case end.Before(now):
			status = "หมดอายุแล้ว"
		case end.Before(now.AddDate(0, 0, 31)):
			status = "ครบกำหนดภายใน 30 วัน"
		default:
			status = "อยู่ในระยะใช้งาน"
		}
	}
	dir := os.Getenv("BACKUP_DIR")
	if dir == "" {
		dir = "backups"
	}
	c.JSON(200, gin.H{"database": db, "version": appVersion, "available": os.Getenv("AVAILABLE_VERSION"), "license_customer": os.Getenv("LICENSE_CUSTOMER"), "license_until": until, "license_status": status, "last_backup": lastBackup(dir)})
}
