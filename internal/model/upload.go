package model

import (
	"errors"
	"time"

	"gorm.io/gorm"
)

// Upload records one stored model or dataset file. Rows are scoped to the
// uploader (OwnerID), even for public objects that share a destination prefix:
// "我的上传" shows only the caller's own history.
type Upload struct {
	ID         uint64    `gorm:"primaryKey" json:"id"`
	OwnerID    int64     `gorm:"not null;index" json:"-"`
	Kind       string    `gorm:"size:16;not null" json:"kind"`
	Visibility string    `gorm:"size:16;not null" json:"visibility"`
	Name       string    `gorm:"size:512;not null" json:"name"`
	Path       string    `gorm:"size:1024;not null" json:"path"`
	Size       int64     `gorm:"not null;default:0" json:"size"`
	ETag       string    `gorm:"size:128" json:"-"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// RecordUpload inserts or updates one file record. Uploading the same file
// again refreshes its size and timestamp instead of creating a duplicate row.
func RecordUpload(record *Upload) error {
	if DB == nil {
		return errors.New("database is not initialized")
	}
	var existing Upload
	err := DB.Where("owner_id = ? AND kind = ? AND visibility = ? AND name = ? AND path = ?",
		record.OwnerID, record.Kind, record.Visibility, record.Name, record.Path).First(&existing).Error
	if err == nil {
		existing.Size = record.Size
		existing.ETag = record.ETag
		if err := DB.Model(&existing).Updates(map[string]any{
			"size":       record.Size,
			"etag":       record.ETag,
			"updated_at": time.Now().UTC(),
		}).Error; err != nil {
			return err
		}
		record.ID = existing.ID
		record.CreatedAt = existing.CreatedAt
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if record.CreatedAt.IsZero() {
		record.CreatedAt = time.Now().UTC()
	}
	return DB.Create(record).Error
}

// ListUploadsByOwner lists one user's uploads, newest first. Empty kind or
// visibility means "all".
func ListUploadsByOwner(ownerID int64, kind, visibility string) ([]Upload, error) {
	if DB == nil {
		return nil, errors.New("database is not initialized")
	}
	query := DB.Where("owner_id = ?", ownerID)
	if kind != "" {
		query = query.Where("kind = ?", kind)
	}
	if visibility != "" {
		query = query.Where("visibility = ?", visibility)
	}
	var rows []Upload
	err := query.Order("updated_at DESC").Order("id DESC").Find(&rows).Error
	return rows, err
}

// GetUploadForOwner returns one record only when it belongs to ownerID.
func GetUploadForOwner(ownerID int64, id uint64) (*Upload, error) {
	if DB == nil {
		return nil, errors.New("database is not initialized")
	}
	var row Upload
	err := DB.Where("id = ? AND owner_id = ?", id, ownerID).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// DeleteUpload removes one record by id.
func DeleteUpload(id uint64) error {
	if DB == nil {
		return errors.New("database is not initialized")
	}
	return DB.Delete(&Upload{}, id).Error
}

// UploadSessionModeSingle and UploadSessionModeMultipart distinguish the two
// direct-to-S3 upload flows. Single uploads use one presigned PUT; multipart
// uploads can be resumed after a refresh or network failure.
const (
	UploadSessionModeSingle    = "single"
	UploadSessionModeMultipart = "multipart"
)

// UploadSession tracks a direct-to-S3 upload started from the browser. The
// browser receives presigned URLs and talks to S3 directly; this row keeps
// ownership, the destination key and the S3 multipart upload id server-side.
type UploadSession struct {
	ID          uint64    `gorm:"primaryKey" json:"-"`
	OwnerID     int64     `gorm:"not null;index" json:"-"`
	Kind        string    `gorm:"size:16;not null" json:"-"`
	Visibility  string    `gorm:"size:16;not null" json:"-"`
	Name        string    `gorm:"size:512;not null" json:"-"`
	Path        string    `gorm:"size:1024;not null" json:"-"`
	Size        int64     `gorm:"not null;default:0" json:"-"`
	ContentType string    `gorm:"size:255" json:"-"`
	Fingerprint string    `gorm:"size:255" json:"-"`
	Mode        string    `gorm:"size:16;not null" json:"-"`
	ObjectKey   string    `gorm:"size:1024;not null" json:"-"`
	S3UploadID  string    `gorm:"column:s3_upload_id;size:512" json:"-"`
	PartSize    int64     `gorm:"not null;default:0" json:"-"`
	PartCount   int32     `gorm:"not null;default:0" json:"-"`
	ExpiresAt   time.Time `gorm:"index" json:"-"`
	CreatedAt   time.Time `json:"-"`
	UpdatedAt   time.Time `json:"-"`
}

func CreateUploadSession(session *UploadSession) error {
	if DB == nil {
		return errors.New("database is not initialized")
	}
	now := time.Now().UTC()
	if session.CreatedAt.IsZero() {
		session.CreatedAt = now
	}
	session.UpdatedAt = now
	return DB.Create(session).Error
}

func GetUploadSessionForOwner(ownerID int64, id uint64) (*UploadSession, error) {
	if DB == nil {
		return nil, errors.New("database is not initialized")
	}
	var row UploadSession
	err := DB.Where("id = ? AND owner_id = ?", id, ownerID).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// FindReusableUploadSession looks for a non-expired multipart session for the
// same destination and client file so a retry can resume uploaded parts.
func FindReusableUploadSession(ownerID int64, kind, visibility, name, path, fingerprint string, size int64) (*UploadSession, error) {
	if DB == nil {
		return nil, errors.New("database is not initialized")
	}
	query := DB.Where(
		"owner_id = ? AND kind = ? AND visibility = ? AND name = ? AND path = ? AND size = ? AND fingerprint = ? AND mode = ? AND expires_at > ?",
		ownerID, kind, visibility, name, path, size, fingerprint, UploadSessionModeMultipart, time.Now().UTC(),
	)
	var row UploadSession
	err := query.Order("updated_at DESC").Order("id DESC").First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func TouchUploadSession(id uint64, expiresAt time.Time) error {
	if DB == nil {
		return errors.New("database is not initialized")
	}
	return DB.Model(&UploadSession{}).Where("id = ?", id).Updates(map[string]any{
		"expires_at": expiresAt,
		"updated_at": time.Now().UTC(),
	}).Error
}

func DeleteUploadSession(id uint64) error {
	if DB == nil {
		return errors.New("database is not initialized")
	}
	return DB.Delete(&UploadSession{}, id).Error
}

func ListExpiredUploadSessions(now time.Time, limit int) ([]UploadSession, error) {
	if DB == nil {
		return nil, errors.New("database is not initialized")
	}
	if limit <= 0 {
		limit = 20
	}
	var rows []UploadSession
	err := DB.Where("expires_at <= ?", now.UTC()).Order("expires_at ASC").Limit(limit).Find(&rows).Error
	return rows, err
}
