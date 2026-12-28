package model

import "time"

const (
	// LicenseInquiryStatusNew is the only state a lead starts in. Follow-up
	// happens outside the site, so no further states are modelled yet.
	LicenseInquiryStatusNew = "new"
)

// LicenseInquiry is one "申请授权 / 联系发布方" lead submitted from a
// commercial-licence model's detail page. The row keeps a snapshot of the
// publisher and username so the lead stays readable after the catalog or the
// account changes. Contact details are supplied by the user and are never
// shown publicly.
type LicenseInquiry struct {
	ID           int64     `gorm:"primaryKey" json:"id"`
	ModelName    string    `gorm:"size:128;not null;index" json:"model"`
	Publisher    string    `gorm:"size:120" json:"publisher"`
	UserID       int64     `gorm:"not null;index" json:"user_id"`
	Username     string    `gorm:"size:32" json:"username"`
	Organization string    `gorm:"size:200" json:"organization"`
	Contact      string    `gorm:"size:200;not null" json:"contact"`
	Purpose      string    `gorm:"type:text;not null" json:"purpose"`
	Status       string    `gorm:"size:16;not null;default:new" json:"status"`
	CreatedAt    time.Time `json:"created_at"`
}

func (LicenseInquiry) TableName() string { return "license_inquiries" }
