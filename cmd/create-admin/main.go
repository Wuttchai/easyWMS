// create-admin provisions the first administrator without enabling demo accounts.
package main

import (
	"easywms-demo-v3/internal/auth"
	"easywms-demo-v3/internal/config"
	"easywms-demo-v3/internal/database"
	"easywms-demo-v3/internal/models"
	"fmt"
	"gorm.io/gorm"
	"log"
	"os"
	"strings"
)

func main() {
	if err := config.LoadDotEnv(".env"); err != nil {
		log.Fatal(err)
	}
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		log.Fatal(err)
	}
	if os.Getenv("SEED_DEMO") == "true" {
		log.Fatal("disable SEED_DEMO before creating the first administrator")
	}
	username := strings.TrimSpace(os.Getenv("ADMIN_USERNAME"))
	password := os.Getenv("ADMIN_PASSWORD")
	if username == "" || len(password) < 12 || len(password) > 72 {
		log.Fatal("set ADMIN_USERNAME and ADMIN_PASSWORD (12 to 72 bytes)")
	}
	db, err := database.Connect(cfg)
	if err != nil {
		log.Fatal(err)
	}
	if err = database.MigrateAndSeed(db); err != nil {
		log.Fatal(err)
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(9371042)").Error; err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&models.Employee{}).Count(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			return fmt.Errorf("accounts already exist; first-admin provisioning refused")
		}
		return tx.Create(&models.Employee{Code: "ADMIN", Name: username, Username: username, PasswordHash: auth.HashPassword(password), Role: "ADMIN", Active: true}).Error
	})
	if err != nil {
		log.Fatal(err)
	}
	log.Print("First administrator created; clear ADMIN_PASSWORD from your environment")
}
