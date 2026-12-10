package model

import "time"

// Verification channels and purposes. A code is bound to its channel, so a
// code issued for an email address can never be replayed against a phone
// number (or the other way round) even when the two strings happen to be
// equal.
const (
	ChannelEmail = "email"
	ChannelSMS   = "sms"

	PurposeRegister = "register"
)

// PurposeValues lists the purposes a client may request.
var PurposeValues = []string{PurposeRegister}

// ChannelValues lists the deliverable channels.
var ChannelValues = []string{ChannelEmail, ChannelSMS}

type VerificationCode struct {
	ID      int64  `gorm:"primaryKey" json:"id"`
	Channel string `gorm:"size:16;not null;default:email" json:"channel"`
	// Email and Phone are both present because a row carries exactly one
	// target: the target lives in the column that names its kind, which
	// avoids a data migration on a table that predates SMS support.
	Email      string     `gorm:"size:254;index:idx_verification_lookup,priority:1" json:"email"`
	Phone      string     `gorm:"size:32;index:idx_verification_phone" json:"phone"`
	Purpose    string     `gorm:"size:32;not null;index:idx_verification_lookup,priority:2" json:"purpose"`
	CodeHash   string     `gorm:"size:64;not null" json:"-"`
	IP         string     `gorm:"size:64" json:"ip"`
	Attempts   int        `gorm:"not null;default:0" json:"attempts"`
	ExpiresAt  time.Time  `gorm:"index" json:"expires_at"`
	ConsumedAt *time.Time `json:"-"`
	CreatedAt  time.Time  `gorm:"index:idx_verification_lookup,priority:3" json:"created_at"`
}

func (VerificationCode) TableName() string { return "verification_codes" }

func (v *VerificationCode) IsConsumed() bool { return v.ConsumedAt != nil }

// Target returns the address the code was issued to, independent of channel.
func (v *VerificationCode) Target() string {
	if v.Channel == ChannelSMS {
		return v.Phone
	}
	return v.Email
}
