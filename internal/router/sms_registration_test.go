package router_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/suanova/medrouter/internal/common"
	"github.com/suanova/medrouter/internal/config"
	"github.com/suanova/medrouter/internal/model"
)

func (a *testApp) registerWithPhone(username, phone, password, code string) (*http.Response, envelope) {
	a.t.Helper()
	return a.request(http.MethodPost, "/api/user/register", map[string]any{
		"username":          username,
		"phone":             phone,
		"channel":           model.ChannelSMS,
		"password":          password,
		"verification_code": code,
	})
}

func (a *testApp) sendCode(body map[string]any) envelope {
	a.t.Helper()
	_, env := a.request(http.MethodPost, "/api/verification/send", body)
	return env
}

func insertSMSCode(t *testing.T, cfg *config.Config, phone, code string, mutate func(*model.VerificationCode)) *model.VerificationCode {
	t.Helper()
	normalized := common.NormalizePhone(phone)
	now := time.Now().UTC()
	record := &model.VerificationCode{
		Channel:   model.ChannelSMS,
		Phone:     normalized,
		Purpose:   model.PurposeRegister,
		CodeHash:  common.VerificationCodeHash(cfg.SessionSecret, common.VerificationSubject(model.ChannelSMS, normalized), model.PurposeRegister, code),
		IP:        "192.0.2.11",
		ExpiresAt: now.Add(cfg.VerificationCodeTTL),
		CreatedAt: now,
	}
	if mutate != nil {
		mutate(record)
	}
	if err := model.DB.Create(record).Error; err != nil {
		t.Fatalf("insert sms code: %v", err)
	}
	return record
}

func TestSMSVerificationRegistration(t *testing.T) {
	app := newTestApp(t, func(c *config.Config) {
		c.EmailVerificationEnabled = false
		c.SMSVerificationEnabled = true
	})
	const phone = "13812345678"

	// The send endpoint accepts a bare mainland number and stores an
	// SMS-channel code against the canonical E.164 form.
	env := app.sendCode(map[string]any{"phone": phone})
	app.mustSuccess(env, "send sms code")
	var sent model.VerificationCode
	if err := model.DB.Where("channel = ?", model.ChannelSMS).Order("created_at DESC").First(&sent).Error; err != nil {
		t.Fatalf("load sent code: %v", err)
	}
	if sent.Phone != "+8613812345678" {
		t.Fatalf("stored phone = %q, want +8613812345678", sent.Phone)
	}
	if sent.Email != "" {
		t.Fatalf("an sms code must not carry an email, got %q", sent.Email)
	}

	// Registration consumes the code and records the verified number.
	insertSMSCode(t, app.cfg, phone, "123456", nil)
	_, env = app.registerWithPhone("Carol", phone, "Passw0rd", "123456")
	app.mustSuccess(env, "register with phone")
	user := decodeUser(t, env)
	if !user.PhoneVerified {
		t.Fatal("registered user should have a verified phone")
	}
	if user.Phone != "+8613812345678" {
		t.Fatalf("user phone = %q, want the canonical form", user.Phone)
	}
	if user.Email != "" {
		t.Fatalf("phone-only registration must not invent an email, got %q", user.Email)
	}

	// A number that is already registered cannot be reused.
	insertSMSCode(t, app.cfg, phone, "654321", nil)
	resp, env := app.registerWithPhone("Dana", phone, "Passw0rd", "654321")
	app.mustCode(resp, env, http.StatusOK, "PHONE_TAKEN", "duplicate phone")

	// A wrong code is rejected and counted.
	insertSMSCode(t, app.cfg, "13900000000", "123456", nil)
	resp, env = app.registerWithPhone("Erin", "13900000000", "Passw0rd", "000000")
	app.mustCode(resp, env, http.StatusOK, "VERIFICATION_INVALID", "wrong sms code")

	// A code issued for an email address must not be redeemable against a
	// number: the hash is bound to the channel, not just the string.
	insertVerificationCode(t, app.cfg, "13800000000@example.com", "111111", nil)
	resp, env = app.registerWithPhone("Frank", "13800000000", "Passw0rd", "111111")
	app.mustCode(resp, env, http.StatusOK, "VERIFICATION_REQUIRED", "cross-channel code")
}

func TestSMSVerificationDisabled(t *testing.T) {
	app := newTestApp(t, func(c *config.Config) {
		c.EmailVerificationEnabled = false
		c.SMSVerificationEnabled = false
	})

	env := app.sendCode(map[string]any{"phone": "13812345678"})
	if env.Success || env.Code != "SMS_VERIFICATION_DISABLED" {
		t.Fatalf("send should be refused when sms is off, got code=%q message=%q", env.Code, env.Message)
	}

	resp, env := app.registerWithPhone("Carol", "13812345678", "Passw0rd", "123456")
	app.mustCode(resp, env, http.StatusOK, "SMS_VERIFICATION_DISABLED", "register with sms off")
}

func TestSendVerificationRequiresAnIdentifier(t *testing.T) {
	app := newTestApp(t, func(c *config.Config) {
		c.EmailVerificationEnabled = true
		c.SMSVerificationEnabled = true
	})

	env := app.sendCode(map[string]any{})
	if env.Success || env.Code != "INVALID_REQUEST" {
		t.Fatalf("empty request should be rejected, got code=%q message=%q", env.Code, env.Message)
	}

	env = app.sendCode(map[string]any{"phone": "12345"})
	if env.Success || env.Code != "INVALID_PHONE" {
		t.Fatalf("malformed phone should be rejected, got code=%q message=%q", env.Code, env.Message)
	}
}
