// Package sms delivers verification codes over short message services.
//
// The service layer treats a Provider as a black box: it hands over a
// VerificationCode payload and gets back either nil or the transport error.
// Provider-specific shaping (templates, signatures, signatures per request)
// stays inside the provider, so the verification flow never learns what
// vendor is behind it.
package sms

import (
	"context"
	"errors"
	"log"
	"time"
)

// Message is one verification SMS. Minutes is available to templates that
// state the validity window in their text; an approved template that hardcodes
// it simply does not reference the value, and the vendor will not accept
// free-form text either way.
type Message struct {
	Phone   string
	Code    string
	Minutes int
}

// Provider sends verification messages.
type Provider interface {
	// Name identifies the provider in logs and status output.
	Name() string
	// Send delivers one message. Returning nil means the vendor accepted
	// it; a nil error is not proof of delivery, which is what the send
	// receipt API is for.
	Send(ctx context.Context, msg Message) error
}

// ErrDisabled is returned when no provider is configured.
var ErrDisabled = errors.New("sms provider is not configured")

// DebugProvider logs the code instead of sending it. It must never be used
// in production without an explicit override, the same way email debug mode
// is guarded.
type DebugProvider struct {
	SystemName string
}

func (p DebugProvider) Name() string { return "debug" }

func (p DebugProvider) Send(_ context.Context, msg Message) error {
	log.Printf("WARN [sms-debug] verification sms suppressed to=%s code=%s ttl_minutes=%d",
		maskPhone(msg.Phone), msg.Code, msg.Minutes)
	return nil
}

// NoopProvider fails every send. It exists so a deployment that turns SMS
// verification on without credentials fails loudly at the point of use
// rather than silently accepting a code the user never received.
type NoopProvider struct{}

func (NoopProvider) Name() string { return "none" }

func (NoopProvider) Send(context.Context, Message) error { return ErrDisabled }

// Options carries the provider settings. It is kept separate from
// config.Config so the package can be exercised in tests without loading a
// whole application configuration.
type Options struct {
	Debug      bool
	SystemName string

	Endpoint       string
	PublicKey      string
	PrivateKey     string
	ProjectID      string
	TemplateID     string
	TemplateParams []string
	Signature      string
	Timeout        time.Duration
}

// NewProvider builds the provider described by opts. A debug deployment
// always wins: it is the only way to exercise the flow without spending
// messages.
func NewProvider(opts Options) Provider {
	if opts.Debug {
		return DebugProvider{SystemName: opts.SystemName}
	}
	if opts.PublicKey == "" || opts.PrivateKey == "" || opts.TemplateID == "" {
		return NoopProvider{}
	}
	return NewUSMSClient(USMSConfig{
		Endpoint:       opts.Endpoint,
		PublicKey:      opts.PublicKey,
		PrivateKey:     opts.PrivateKey,
		ProjectID:      opts.ProjectID,
		TemplateID:     opts.TemplateID,
		TemplateParams: opts.TemplateParams,
		Signature:      opts.Signature,
		Timeout:        opts.Timeout,
	})
}

// maskPhone keeps the country code and the last four digits. A full number
// in a log line is personal data that outlives its purpose.
func maskPhone(phone string) string {
	runes := []rune(phone)
	if len(runes) <= 7 {
		return "***"
	}
	return string(runes[:len(runes)-7]) + "****" + string(runes[len(runes)-4:])
}
