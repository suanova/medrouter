package model

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/suanova/medrouter/internal/common"
	"github.com/suanova/medrouter/internal/config"
)

var DB *gorm.DB

// InitDB opens the configured database, applies migrations and seeds the
// optional initial administrator account.
func InitDB(cfg *config.Config) error {
	gormCfg := &gorm.Config{
		Logger: logger.New(
			log.New(os.Stdout, "[gorm] ", log.LstdFlags),
			logger.Config{
				SlowThreshold:             500 * time.Millisecond,
				LogLevel:                  logger.Warn,
				IgnoreRecordNotFoundError: true,
				Colorful:                  false,
			},
		),
		NowFunc: func() time.Time { return time.Now().UTC() },
	}

	var dialector gorm.Dialector
	isPostgres := strings.HasPrefix(cfg.SQLDSN, "postgres://") || strings.HasPrefix(cfg.SQLDSN, "postgresql://")

	if cfg.SQLDSN != "" && !isPostgres {
		return fmt.Errorf("SQL_DSN must start with postgres:// or postgresql:// (leave empty for SQLite)")
	}

	if isPostgres {
		dialector = postgres.Open(cfg.SQLDSN)
	} else {
		if err := os.MkdirAll(filepath.Dir(cfg.SQLitePath), 0o755); err != nil {
			return fmt.Errorf("create sqlite directory: %w", err)
		}
		dsn := fmt.Sprintf(
			"file:%s?_pragma=busy_timeout(30000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)",
			cfg.SQLitePath,
		)
		dialector = sqlite.Open(dsn)
	}

	db, err := gorm.Open(dialector, gormCfg)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("get sql.DB: %w", err)
	}
	if isPostgres {
		sqlDB.SetMaxOpenConns(cfg.DBMaxOpenConns)
		sqlDB.SetMaxIdleConns(maxInt(2, cfg.DBMaxOpenConns/2))
		sqlDB.SetConnMaxLifetime(time.Hour)
	} else {
		// SQLite is a single writer. A single connection avoids SQLITE_BUSY
		// between concurrent writers; read concurrency is not a first-version
		// concern. Do not share one SQLite file between processes.
		sqlDB.SetMaxOpenConns(1)
	}
	sqlDB.SetConnMaxIdleTime(5 * time.Minute)

	if isPostgres {
		log.Printf("database: postgresql")
	} else {
		log.Printf("database: sqlite path=%s", cfg.SQLitePath)
	}

	// The first workspace index keyed (owner, source) only, which prevented a
	// model from having both a deployment and a fine-tune. DropIndex emits a
	// bare DROP INDEX without IF EXISTS, so on a database that never carried
	// this index the drop fails with SQLSTATE 42704 and is logged at Warn.
	_ = db.Exec("DROP INDEX IF EXISTS idx_workspaces_owner_source").Error
	// Replies left behind by an older concurrent delete would block the new
	// cascade foreign key, so drop them before AutoMigrate adds it.
	if db.Migrator().HasTable(&DiscussionReply{}) && db.Migrator().HasTable(&DiscussionThread{}) {
		if err := db.Exec("DELETE FROM discussion_replies WHERE thread_id NOT IN (SELECT id FROM discussion_threads)").Error; err != nil {
			log.Printf("WARN discussions: orphan reply cleanup failed: %v", err)
		}
	}
	if err := db.AutoMigrate(&User{}, &UserSession{}, &VerificationCode{}, &OAuthBinding{}, &Favorite{}, &Workspace{}, &Upload{}, &UploadSession{}, &UploadDestination{}, &DiscussionThread{}, &DiscussionReply{}, &LicenseInquiry{}, &AuditLog{}); err != nil {
		return fmt.Errorf("auto migrate: %w", err)
	}
	// Threads created before dataset discussions existed have no target_kind.
	if err := db.Model(&DiscussionThread{}).Where("target_kind = '' OR target_kind IS NULL").
		Update("target_kind", DiscussionKindModel).Error; err != nil {
		log.Printf("WARN discussions: target kind backfill failed: %v", err)
	}
	// Licence inquiries created before datasets were supported are model
	// leads; AutoMigrate adds resource_type but an explicit backfill keeps
	// older engines consistent.
	if err := db.Model(&LicenseInquiry{}).Where("resource_type = '' OR resource_type IS NULL").
		Update("resource_type", LicenseInquiryResourceModel).Error; err != nil {
		log.Printf("WARN license inquiries: resource type backfill failed: %v", err)
	}
	// One upload history row per owner/destination/file. Older databases may
	// contain duplicate rows from concurrent uploads; keep the newest before
	// creating the unique index used by the atomic upsert.
	if err := db.Exec("DELETE FROM uploads WHERE id NOT IN (SELECT MAX(id) FROM uploads GROUP BY owner_id, kind, visibility, name, path)").Error; err != nil {
		log.Printf("WARN uploads: duplicate cleanup failed: %v", err)
	}
	if err := db.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_uploads_identity ON uploads (owner_id, kind, visibility, name, path)").Error; err != nil {
		log.Printf("WARN uploads: unique upload index was not created: %v", err)
	}
	// Rows written before SMS support existed have no channel. AutoMigrate's
	// column default covers most databases, but a default is only applied on
	// insert in some engines, so the backfill is explicit and idempotent.
	if err := db.Model(&VerificationCode{}).Where("channel = '' OR channel IS NULL").
		Update("channel", ChannelEmail).Error; err != nil {
		log.Printf("WARN verification codes: channel backfill failed: %v", err)
	}
	// One workspace per (owner, kind) for regular users, except deployments:
	// an inference workspace is per model version, so a user may hold several.
	// Administrator rows carry admin_exempt=true, so a partial index lets them
	// hold several workspaces of one kind. Created outside AutoMigrate so an
	// older database that still contains duplicates can start: the index is
	// skipped with a warning, and the service layer still enforces the rule.
	_ = db.Exec("DROP INDEX IF EXISTS idx_workspaces_owner_kind").Error
	if err := db.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_workspaces_owner_kind ON workspaces (owner_id, kind) WHERE admin_exempt = false AND kind <> 'inference'").Error; err != nil {
		log.Printf("WARN workspaces: the one-per-kind index was not created; remove duplicate rows and restart: %v", err)
	} else {
		// The per-favorite index it replaced is no longer the rule.
		_ = db.Exec("DROP INDEX IF EXISTS idx_workspaces_owner_kind_source").Error
	}
	DB = db

	if err := seedAdmin(cfg); err != nil {
		return err
	}
	return nil
}

func seedAdmin(cfg *config.Config) error {
	username := common.NormalizeUsername(cfg.InitialAdminUser)
	if username == "" || cfg.InitialAdminPass == "" {
		return nil
	}
	if err := common.ValidateUsername(username); err != nil {
		return fmt.Errorf("INITIAL_ADMIN_USERNAME invalid: %w", err)
	}
	if err := common.ValidatePassword(cfg.InitialAdminPass); err != nil {
		return fmt.Errorf("INITIAL_ADMIN_PASSWORD invalid: %w", err)
	}

	var existing User
	err := DB.Where("username = ?", username).First(&existing).Error
	if err == nil {
		return nil
	}
	if err != gorm.ErrRecordNotFound {
		return fmt.Errorf("look up initial admin: %w", err)
	}

	hash, err := common.HashPassword(cfg.InitialAdminPass)
	if err != nil {
		return fmt.Errorf("hash initial admin password: %w", err)
	}

	admin := User{
		Username:     username,
		DisplayName:  username,
		PasswordHash: hash,
		Email:        common.NormalizeEmail(cfg.InitialAdminEmail),
		Role:         RoleRoot,
		Status:       StatusEnabled,
		AuthVersion:  1,
	}
	if admin.Email != "" {
		now := time.Now().UTC()
		admin.EmailVerifiedAt = &now
	}
	if err := DB.Create(&admin).Error; err != nil {
		return fmt.Errorf("create initial admin: %w", err)
	}
	log.Printf("seeded initial admin account username=%s", username)
	return nil
}

// Close closes the underlying database handle.
func Close() error {
	if DB == nil {
		return nil
	}
	sqlDB, err := DB.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
