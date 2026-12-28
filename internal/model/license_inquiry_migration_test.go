package model

import (
	"path/filepath"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"github.com/suanova/medrouter/internal/config"
)

func TestLicenseInquiryMigrationBackfillsModelType(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "legacy.db")
	legacy, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	if err != nil {
		t.Fatalf("open legacy db: %v", err)
	}
	if err := legacy.Exec(`CREATE TABLE license_inquiries (
		id integer PRIMARY KEY AUTOINCREMENT,
		model_name text NOT NULL,
		publisher text,
		user_id integer NOT NULL,
		username text,
		organization text,
		contact text NOT NULL,
		purpose text NOT NULL,
		status text NOT NULL DEFAULT 'new',
		created_at datetime
	)`).Error; err != nil {
		t.Fatalf("create legacy table: %v", err)
	}
	if err := legacy.Exec(`INSERT INTO license_inquiries
		(model_name, publisher, user_id, username, organization, contact, purpose, status, created_at)
		VALUES ('dipath-2d-unet', 'Dipath', 7, 'alice', '', 'alice@example.com', '试点', 'new', CURRENT_TIMESTAMP)`).Error; err != nil {
		t.Fatalf("insert legacy row: %v", err)
	}
	sqlDB, _ := legacy.DB()
	_ = sqlDB.Close()

	cfg := &config.Config{SQLitePath: dbPath, DBMaxOpenConns: 1}
	if err := InitDB(cfg); err != nil {
		t.Fatalf("InitDB: %v", err)
	}
	t.Cleanup(func() {
		_ = Close()
		DB = nil
	})

	var row LicenseInquiry
	if err := DB.First(&row).Error; err != nil {
		t.Fatalf("load migrated row: %v", err)
	}
	if row.ResourceType != LicenseInquiryResourceModel || row.ResourceName != "dipath-2d-unet" {
		t.Fatalf("migrated row = %+v", row)
	}
}
