package sms

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ucloud/ucloud-sdk-go/services/usms"
	"github.com/ucloud/ucloud-sdk-go/ucloud"
	"github.com/ucloud/ucloud-sdk-go/ucloud/auth"
)

// USMSConfig configures the USMS (算丰云短信服务) client.
//
// The vendor issues PublicKey/PrivateKey pairs from the API key console, and
// ProjectID from the resource dashboard. TemplateID must point at an
// approved template; the variable list is fixed by that template, so the
// code and the validity window are passed positionally in that order.
type USMSConfig struct {
	// Endpoint overrides the SDK's built-in gateway (api.ucloud.cn). Leave it
	// empty unless a deployment publishes its own host.
	Endpoint   string
	PublicKey  string
	PrivateKey string
	ProjectID  string
	TemplateID string
	// TemplateParams names the variables the approved template takes, in
	// order. "{code}" is replaced by the verification code and "{minutes}" by
	// the validity window; anything else is sent verbatim. The template fixes
	// the count, so this must match it: a template with one {1} rejects a
	// second parameter (RetCode 18003).
	TemplateParams []string
	// Signature is the approved 短信签名. It is required for mainland
	// numbers and optional for international ones.
	Signature string
	Timeout   time.Duration
}

// USMSClient sends verification messages through the vendor's official Go
// SDK (ucloud-sdk-go). The reference implementation we know works uses the
// same SDK; letting it shape the request and compute the signature keeps us
// from drifting from the wire format the gateway accepts.
type USMSClient struct {
	cfg    USMSConfig
	client *usms.USMSClient
}

func NewUSMSClient(cfg USMSConfig) *USMSClient {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 8 * time.Second
	}
	if len(cfg.TemplateParams) == 0 {
		// The common verification template carries the code alone; a template
		// that also states the window must list both explicitly.
		cfg.TemplateParams = []string{"{code}"}
	}

	ucloudConfig := ucloud.NewConfig()
	// NewConfig already points BaseUrl at the public gateway. Only an explicit
	// override replaces it: the brand's domain resolves to the same IP but the
	// gateway routes by Host, and the tenant partition behind it does not know
	// this account (RetCode 172).
	if endpoint := strings.TrimSpace(cfg.Endpoint); endpoint != "" {
		ucloudConfig.BaseUrl = endpoint
	}
	// The SDK omits an empty ProjectId instead of sending it blank, which is
	// what a primary account needs; a sub-account must configure one.
	ucloudConfig.ProjectId = strings.TrimSpace(cfg.ProjectID)
	ucloudConfig.Timeout = cfg.Timeout

	credential := auth.NewCredential()
	credential.PublicKey = cfg.PublicKey
	credential.PrivateKey = cfg.PrivateKey

	return &USMSClient{
		cfg:    cfg,
		client: usms.NewClient(&ucloudConfig, &credential),
	}
}

func (c *USMSClient) Name() string { return "usms" }

// Send submits one SendUSMSMessage request.
//
// Template variables follow USMSConfig.TemplateParams. They are positional,
// and the approved template fixes both their count and their meaning: sending
// a parameter the template does not declare is rejected (RetCode 18003), and
// sending them in the wrong order silently produces the wrong text.
func (c *USMSClient) Send(ctx context.Context, msg Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	req := c.client.NewSendUSMSMessageRequest()
	req.PhoneNumbers = []string{gatewayPhone(msg.Phone)}
	req.TemplateId = ucloud.String(c.cfg.TemplateID)
	req.TemplateParams = renderTemplateParams(c.cfg.TemplateParams, msg)
	if signature := strings.TrimSpace(c.cfg.Signature); signature != "" {
		req.SigContent = ucloud.String(signature)
	}

	// The SDK has no context support, so honour the caller's deadline by
	// shrinking the request timeout; a cancelled flow must not keep the send
	// in flight after the code has already expired.
	if deadline, ok := ctx.Deadline(); ok {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return context.DeadlineExceeded
		}
		if remaining < c.cfg.Timeout {
			req.WithTimeout(remaining)
		}
	}

	res, err := c.client.SendUSMSMessage(req)
	if err != nil {
		// The SDK reports the RetCode but leaves GetMessage() empty: the
		// service response shadows the embedded field with its own Message.
		// Carry the vendor text ourselves so the log says why it was rejected.
		if res != nil && strings.TrimSpace(res.Message) != "" {
			return fmt.Errorf("usms: %w: %s", err, res.Message)
		}
		return fmt.Errorf("usms: %w", err)
	}
	return nil
}

// renderTemplateParams turns the configured variable list into the values the
// gateway expects. Unknown placeholders are passed through unchanged so a
// template with a fixed word can still be described in configuration.
func renderTemplateParams(specs []string, msg Message) []string {
	params := make([]string, 0, len(specs))
	for _, spec := range specs {
		switch strings.TrimSpace(spec) {
		case "{code}":
			params = append(params, msg.Code)
		case "{minutes}":
			params = append(params, strconv.Itoa(msg.Minutes))
		default:
			params = append(params, spec)
		}
	}
	return params
}

// gatewayPhone rewrites the stored E.164 number into the form the gateway
// documents: "(86)13812345678". A gateway that receives "+8613812345678"
// treats the plus sign as part of the number and rejects it as invalid
// (RetCode 18014), so the conversion is not cosmetic.
//
// Numbers without a "+" are passed through untouched: the gateway reads a bare
// number as a mainland mobile.
func gatewayPhone(phone string) string {
	value := strings.TrimSpace(phone)
	if strings.HasPrefix(value, "(") {
		// Already in "(cc)number" form.
		return value
	}
	if strings.HasPrefix(value, "+") {
		value = value[1:]
	} else if strings.HasPrefix(value, "00") {
		value = value[2:]
	} else {
		return value
	}
	digits := onlyDigits(value)
	if digits == "" {
		return phone
	}
	code, rest := splitCountryCode(digits)
	if rest == "" {
		return phone
	}
	return "(" + code + ")" + rest
}

// countryCodes is the set this service can plausibly see, longest first so the
// match is greedy (852 must win over 85, which is not a code but a prefix).
var countryCodes = []string{
	"886", "852", "853", "855", "856",
	"1", "7", "20", "27", "30", "31", "32", "33", "34", "36", "39",
	"40", "41", "43", "44", "45", "46", "47", "48", "49",
	"51", "52", "53", "54", "55", "56", "57", "58",
	"60", "61", "62", "63", "64", "65", "66",
	"81", "82", "84", "86", "90", "91", "92", "93", "94", "95", "98",
}

func splitCountryCode(digits string) (string, string) {
	for _, code := range countryCodes {
		if strings.HasPrefix(digits, code) && len(digits) > len(code) {
			return code, digits[len(code):]
		}
	}
	return "", ""
}

func onlyDigits(value string) string {
	var builder strings.Builder
	for _, r := range value {
		if r >= '0' && r <= '9' {
			builder.WriteRune(r)
		}
	}
	return builder.String()
}
