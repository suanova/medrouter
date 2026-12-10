package sms

import (
	"context"
	"crypto/sha1" // The UAPI signature is SHA1 by contract; this is not a hash we choose.
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// DefaultUSMSEndpoint is the nearest-region gateway published for USMS.
const DefaultUSMSEndpoint = "https://api.usuanova.com/"

// USMSConfig configures the USMS (算丰云短信服务) client.
//
// The vendor issues PublicKey/PrivateKey pairs from the API key console, and
// ProjectID from the resource dashboard. TemplateID must point at an
// approved template; the variable list is fixed by that template, so the
// code and the validity window are passed positionally in that order.
type USMSConfig struct {
	Endpoint   string
	PublicKey  string
	PrivateKey string
	ProjectID  string
	TemplateID string
	// Signature is the approved 短信签名. It is required for mainland
	// numbers and optional for international ones.
	Signature string
	Timeout   time.Duration
}

// USMSClient talks to the UAPI gateway over plain HTTPS. The Go SDK the
// vendor distributes is private ("请联系技术支持"); the wire format is
// documented, so calling it directly removes a dependency we cannot vendor.
type USMSClient struct {
	cfg  USMSConfig
	http *http.Client
}

func NewUSMSClient(cfg USMSConfig) *USMSClient {
	if cfg.Endpoint == "" {
		cfg.Endpoint = DefaultUSMSEndpoint
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 8 * time.Second
	}
	return &USMSClient{
		cfg:  cfg,
		http: &http.Client{Timeout: cfg.Timeout},
	}
}

func (c *USMSClient) Name() string { return "usms" }

// Send submits one SendUSMSMessage request.
//
// Template variables are positional: TemplateParams.0 is the code and
// TemplateParams.1 is the validity in minutes. A deployment whose template
// orders them differently must change both the template and this method
// together; sending them in the wrong order silently produces a message with
// the wrong text, which is worse than a visible failure.
func (c *USMSClient) Send(ctx context.Context, msg Message) error {
	params := map[string]string{
		"Action":           "SendUSMSMessage",
		"PublicKey":        c.cfg.PublicKey,
		"PhoneNumbers.0":   gatewayPhone(msg.Phone),
		"TemplateId":       c.cfg.TemplateID,
		"TemplateParams.0": msg.Code,
		"TemplateParams.1": strconv.Itoa(msg.Minutes),
	}
	// ProjectId is optional for a primary account and required for a
	// sub-account. Sending it empty is not the same as omitting it: the gateway
	// resolves an empty value to "no such project" (RetCode 292).
	if id := strings.TrimSpace(c.cfg.ProjectID); id != "" {
		params["ProjectId"] = id
	}
	if c.cfg.Signature != "" {
		params["SigContent"] = c.cfg.Signature
	}
	params["Signature"] = Sign(params, c.cfg.PrivateKey)

	requestURL, err := buildURL(c.cfg.Endpoint, params)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return fmt.Errorf("usms: build request: %w", err)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("usms: send: %w", err)
	}
	defer res.Body.Close()

	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("usms: read response: %w", err)
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("usms: http %d: %s", res.StatusCode, truncate(string(body), 200))
	}
	return parseSendResponse(body)
}

// parseSendResponse accepts the documented envelope and treats any non-zero
// RetCode as a failure. The vendor returns HTTP 200 for rejected sends, so
// the status line alone would report success for a message nobody received.
func parseSendResponse(body []byte) error {
	var payload struct {
		Action  string `json:"Action"`
		RetCode int    `json:"RetCode"`
		Message string `json:"Message"`
		Session string `json:"SessionNo"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return fmt.Errorf("usms: decode response: %w", err)
	}
	if payload.RetCode != 0 {
		return fmt.Errorf("usms: ret_code=%d message=%s", payload.RetCode, payload.Message)
	}
	return nil
}

// Sign builds the UAPI signature: every request parameter sorted by name,
// each rendered as name+value, concatenated, followed by the private key,
// then SHA1. Values are signed before URL escaping; the gateway escapes
// nothing on our behalf.
func Sign(params map[string]string, privateKey string) string {
	keys := make([]string, 0, len(params))
	for key := range params {
		if key == "Signature" {
			continue
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)

	var builder strings.Builder
	for _, key := range keys {
		builder.WriteString(key)
		builder.WriteString(params[key])
	}
	builder.WriteString(privateKey)
	sum := sha1.Sum([]byte(builder.String()))
	return hex.EncodeToString(sum[:])
}

func buildURL(endpoint string, params map[string]string) (string, error) {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return "", fmt.Errorf("usms: parse endpoint: %w", err)
	}
	query := parsed.Query()
	for key, value := range params {
		query.Set(key, value)
	}
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

func truncate(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return value[:limit] + "..."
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
