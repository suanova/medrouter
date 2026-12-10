package service

import (
	"context"
	"log"
	"net/http"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/suanova/medrouter/internal/common"
	"github.com/suanova/medrouter/internal/config"
	"github.com/suanova/medrouter/internal/model"
	"github.com/suanova/medrouter/internal/sms"
)

type VerificationService struct {
	cfg   *config.Config
	email *EmailService
	sms   sms.Provider
}

func NewVerificationService(cfg *config.Config, email *EmailService, smsProvider sms.Provider) *VerificationService {
	if smsProvider == nil {
		smsProvider = sms.NoopProvider{}
	}
	return &VerificationService{cfg: cfg, email: email, sms: smsProvider}
}

// VerificationRequest is one send request after the transport layer has
// stopped caring which field the client filled in. Channel is optional: an
// email-only request infers "email", a phone-only request infers "sms",
// which keeps older clients working unchanged.
type VerificationRequest struct {
	Channel string
	Email   string
	Phone   string
	Purpose string
}

// Enabled reports whether a channel may be used at all.
func (s *VerificationService) Enabled(channel string) bool {
	switch channel {
	case model.ChannelSMS:
		return s.cfg.SMSVerificationEnabled
	default:
		return s.cfg.EmailVerificationEnabled
	}
}

// ResolveChannel normalises a request into (channel, target).
//
// The returned target is the canonical form that is stored, hashed and
// delivered. Validation happens here and only here, so a send and a later
// verify of the same input can never normalise to different values.
func (s *VerificationService) ResolveChannel(rawChannel, rawEmail, rawPhone string) (string, string, *common.APIError) {
	channel := strings.ToLower(strings.TrimSpace(rawChannel))
	email := common.NormalizeEmail(rawEmail)
	phone := common.NormalizePhone(rawPhone)

	if channel == "" {
		switch {
		case email != "":
			channel = model.ChannelEmail
		case phone != "":
			channel = model.ChannelSMS
		default:
			return "", "", common.NewAPIError("INVALID_REQUEST", "Please provide an email address or a phone number")
		}
	}

	switch channel {
	case model.ChannelEmail:
		if err := common.ValidateEmail(email); err != nil {
			return "", "", err
		}
		return channel, email, nil
	case model.ChannelSMS:
		if err := common.ValidatePhone(phone); err != nil {
			return "", "", err
		}
		return channel, phone, nil
	default:
		return "", "", common.NewAPIError("INVALID_REQUEST", "Unsupported verification channel")
	}
}

// Send issues a verification code after checking format, existence,
// cooldown and per-IP quota.
func (s *VerificationService) Send(req VerificationRequest, ip string) *common.APIError {
	purpose, apiErr := normalizePurpose(req.Purpose)
	if apiErr != nil {
		return apiErr
	}
	channel, target, apiErr := s.ResolveChannel(req.Channel, req.Email, req.Phone)
	if apiErr != nil {
		return apiErr
	}
	if !s.Enabled(channel) {
		if channel == model.ChannelSMS {
			return common.NewAPIError("SMS_VERIFICATION_DISABLED", "SMS verification is disabled")
		}
		return common.NewAPIError("EMAIL_VERIFICATION_DISABLED", "Email verification is disabled")
	}

	if apiErr := s.ensureTargetAvailable(channel, target); apiErr != nil {
		return apiErr
	}

	now := time.Now().UTC()

	var ipCount int64
	if err := model.DB.Model(&model.VerificationCode{}).
		Where("ip = ? AND created_at > ?", truncate(ip, 64), now.Add(-time.Hour)).
		Count(&ipCount).Error; err != nil {
		return common.NewAPIErrorStatus(http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to check rate limit")
	}
	if int(ipCount) >= s.cfg.VerificationIPHourly {
		return common.NewAPIErrorStatus(http.StatusTooManyRequests, "RATE_LIMITED",
			"Too many verification codes requested from this address")
	}

	var latest model.VerificationCode
	err := targetQuery(channel, target).Where("purpose = ?", purpose).
		Order("created_at DESC").First(&latest).Error
	if err == nil && now.Sub(latest.CreatedAt) < s.cfg.VerificationResend {
		wait := int(s.cfg.VerificationResend.Seconds() - now.Sub(latest.CreatedAt).Seconds())
		if wait < 1 {
			wait = 1
		}
		return common.NewAPIErrorStatus(http.StatusTooManyRequests, "RATE_LIMITED",
			"Please wait before requesting another code")
	} else if err != nil && err != gorm.ErrRecordNotFound {
		return common.NewAPIErrorStatus(http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to check cooldown")
	}

	code, err := common.NewVerificationCode()
	if err != nil {
		return common.NewAPIErrorStatus(http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to generate verification code")
	}
	record := &model.VerificationCode{
		Channel:   channel,
		Purpose:   purpose,
		CodeHash:  common.VerificationCodeHash(s.cfg.SessionSecret, verificationSubject(channel, target), purpose, code),
		IP:        truncate(ip, 64),
		ExpiresAt: now.Add(s.cfg.VerificationCodeTTL),
		CreatedAt: now,
	}
	if channel == model.ChannelSMS {
		record.Phone = target
	} else {
		record.Email = target
	}

	if err := model.DB.Transaction(func(tx *gorm.DB) error {
		if err := targetQueryWith(tx, channel, target).
			Where("consumed_at IS NULL").
			Update("consumed_at", now).Error; err != nil {
			return err
		}
		return tx.Create(record).Error
	}); err != nil {
		return common.NewAPIErrorStatus(http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to store verification code")
	}

	if err := s.deliver(channel, target, purpose, code); err != nil {
		// Do not leave a code the user never received.
		_ = model.DB.Delete(&model.VerificationCode{}, record.ID).Error
		log.Printf("WARN verification: delivery failed channel=%s target=%s: %v", channel, common.MaskPhone(target), err)
		if channel == model.ChannelSMS {
			return common.NewAPIErrorStatus(http.StatusInternalServerError, "SMS_SEND_FAILED", "Failed to send verification SMS")
		}
		return common.NewAPIErrorStatus(http.StatusInternalServerError, "EMAIL_SEND_FAILED", "Failed to send verification email")
	}
	return nil
}

// Verify checks a code without consuming it. Failed attempts are persisted
// immediately so that a later transaction rollback cannot reset the counter.
//
// The channel is explicit rather than inferred from the target whenever the
// caller knows it; an empty channel falls back to "contains @" because that
// is the only structural difference between the two targets.
func (s *VerificationService) Verify(rawChannel, rawTarget, purpose, code string) (*model.VerificationCode, *common.APIError) {
	channel := strings.ToLower(strings.TrimSpace(rawChannel))
	target := rawTarget
	if channel == "" {
		if strings.Contains(target, "@") {
			channel = model.ChannelEmail
		} else {
			channel = model.ChannelSMS
		}
	}
	switch channel {
	case model.ChannelEmail:
		target = common.NormalizeEmail(target)
		if err := common.ValidateEmail(target); err != nil {
			return nil, err
		}
	case model.ChannelSMS:
		target = common.NormalizePhone(target)
		if err := common.ValidatePhone(target); err != nil {
			return nil, err
		}
	default:
		return nil, common.NewAPIError("INVALID_REQUEST", "Unsupported verification channel")
	}
	if !s.Enabled(channel) {
		if channel == model.ChannelSMS {
			return nil, common.NewAPIError("SMS_VERIFICATION_DISABLED", "SMS verification is disabled")
		}
		return nil, common.NewAPIError("EMAIL_VERIFICATION_DISABLED", "Email verification is disabled")
	}

	code = strings.TrimSpace(code)
	if code == "" {
		return nil, common.NewAPIError("VERIFICATION_REQUIRED", "Please request and enter a verification code")
	}

	var record model.VerificationCode
	err := targetQuery(channel, target).
		Where("purpose = ? AND consumed_at IS NULL", purpose).
		Order("created_at DESC").First(&record).Error
	if err != nil {
		return nil, common.NewAPIError("VERIFICATION_REQUIRED", "Please request a verification code first")
	}

	now := time.Now().UTC()
	if now.After(record.ExpiresAt) {
		return nil, common.NewAPIError("VERIFICATION_EXPIRED", "The verification code has expired, please request a new one")
	}
	if record.Attempts >= s.cfg.VerificationMaxAttempts {
		return nil, common.NewAPIError("VERIFICATION_TOO_MANY_ATTEMPTS", "Too many incorrect attempts, please request a new code")
	}

	expected := common.VerificationCodeHash(s.cfg.SessionSecret, verificationSubject(channel, target), purpose, code)
	if !common.ConstantTimeEqual(expected, record.CodeHash) {
		_ = model.DB.Model(&model.VerificationCode{}).
			Where("id = ? AND consumed_at IS NULL", record.ID).
			UpdateColumn("attempts", gorm.Expr("attempts + 1")).Error
		if record.Attempts+1 >= s.cfg.VerificationMaxAttempts {
			return nil, common.NewAPIError("VERIFICATION_TOO_MANY_ATTEMPTS", "Too many incorrect attempts, please request a new code")
		}
		return nil, common.NewAPIError("VERIFICATION_INVALID", "Incorrect verification code")
	}
	return &record, nil
}

// VerifyForChannel is kept as an alias for callers that already know the
// channel; it exists only to make the intent readable at call sites.
func (s *VerificationService) VerifyForChannel(channel, target, purpose, code string) (*model.VerificationCode, *common.APIError) {
	return s.Verify(channel, target, purpose, code)
}

// ConsumeTx marks a verified code as used inside the caller's transaction.
func (s *VerificationService) ConsumeTx(tx *gorm.DB, record *model.VerificationCode) *common.APIError {
	now := time.Now().UTC()
	res := tx.Model(&model.VerificationCode{}).
		Where("id = ? AND consumed_at IS NULL", record.ID).
		Update("consumed_at", now)
	if res.Error != nil {
		return common.NewAPIErrorStatus(http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to consume verification code")
	}
	if res.RowsAffected == 0 {
		return common.NewAPIError("VERIFICATION_INVALID", "The verification code has already been used")
	}
	return nil
}

func (s *VerificationService) deliver(channel, target, purpose, code string) error {
	switch channel {
	case model.ChannelSMS:
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return s.sms.Send(ctx, sms.Message{
			Phone:   target,
			Code:    code,
			Minutes: int(s.cfg.VerificationCodeTTL.Minutes()),
		})
	default:
		return s.email.SendVerificationCode(target, code, purpose)
	}
}

// ensureTargetAvailable rejects a target that already belongs to an account.
func (s *VerificationService) ensureTargetAvailable(channel, target string) *common.APIError {
	column := "email"
	takenCode := "EMAIL_TAKEN"
	takenMessage := "This email is already registered"
	internalMessage := "Failed to check email"
	if channel == model.ChannelSMS {
		column = "phone"
		takenCode = "PHONE_TAKEN"
		takenMessage = "This phone number is already registered"
		internalMessage = "Failed to check phone number"
	}
	var count int64
	if err := model.DB.Model(&model.User{}).Where(column+" = ?", target).Count(&count).Error; err != nil {
		return common.NewAPIErrorStatus(http.StatusInternalServerError, "INTERNAL_ERROR", internalMessage)
	}
	if count > 0 {
		return common.NewAPIError(takenCode, takenMessage)
	}
	return nil
}

func normalizePurpose(raw string) (string, *common.APIError) {
	purpose := strings.TrimSpace(raw)
	if purpose == "" {
		return model.PurposeRegister, nil
	}
	for _, allowed := range model.PurposeValues {
		if purpose == allowed {
			return purpose, nil
		}
	}
	return "", common.NewAPIError("INVALID_REQUEST", "Unsupported verification purpose")
}

// verificationSubject is what the code hash is bound to: the channel and
// the canonical target together. It lives in common so tests and future
// channels share one definition.
func verificationSubject(channel, target string) string {
	return common.VerificationSubject(channel, target)
}

// targetQuery scopes a query to one channel's target column.
func targetQuery(channel, target string) *gorm.DB {
	return targetQueryWith(model.DB, channel, target)
}

func targetQueryWith(db *gorm.DB, channel, target string) *gorm.DB {
	query := db.Model(&model.VerificationCode{}).Where("channel = ?", channel)
	if channel == model.ChannelSMS {
		return query.Where("phone = ?", target)
	}
	return query.Where("email = ?", target)
}
