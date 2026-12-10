package common

import (
	"net/mail"
	"regexp"
	"strings"
	"unicode"
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{2,31}$`)

// e164Pattern is the canonical form we store: a plus, a country code that
// does not start with zero, and up to fifteen total digits.
var e164Pattern = regexp.MustCompile(`^\+[1-9]\d{7,14}$`)

// mainlandMobilePattern is the only shape of mainland number we accept once
// the country code is stripped. A number that passes the generic E.164 check
// but not this one is a landline, a service number or a typo.
var mainlandMobilePattern = regexp.MustCompile(`^1[3-9]\d{9}$`)

func NormalizeUsername(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

func ValidateUsername(raw string) *APIError {
	value := strings.TrimSpace(raw)
	if value == "" || !usernamePattern.MatchString(value) {
		return NewAPIError("INVALID_USERNAME",
			"Username must be 3-32 characters and may contain letters, digits, dots, hyphens and underscores")
	}
	return nil
}

// ValidatePassword mirrors the reference implementation: 8-20 characters with
// at least one uppercase letter, one lowercase letter and one digit.
func ValidatePassword(password string) *APIError {
	if len(password) < 8 || len(password) > 20 {
		return NewAPIError("INVALID_PASSWORD", "Password must be between 8 and 20 characters")
	}
	var hasUpper, hasLower, hasDigit bool
	for _, r := range password {
		switch {
		case unicode.IsUpper(r):
			hasUpper = true
		case unicode.IsLower(r):
			hasLower = true
		case unicode.IsDigit(r):
			hasDigit = true
		}
	}
	if !hasUpper || !hasLower || !hasDigit {
		return NewAPIError("INVALID_PASSWORD",
			"Password must contain at least one uppercase letter, one lowercase letter and one digit")
	}
	return nil
}

func NormalizeEmail(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

func ValidateEmail(raw string) *APIError {
	value := strings.TrimSpace(raw)
	if value == "" || len(value) > 254 {
		return NewAPIError("INVALID_EMAIL", "Please enter a valid email address")
	}
	parsed, err := mail.ParseAddress(value)
	if err != nil || !strings.EqualFold(parsed.Address, value) || !strings.Contains(value, "@") {
		return NewAPIError("INVALID_EMAIL", "Please enter a valid email address")
	}
	parts := strings.Split(value, "@")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" || !strings.Contains(parts[1], ".") {
		return NewAPIError("INVALID_EMAIL", "Please enter a valid email address")
	}
	return nil
}

// NormalizePhone rewrites the forms people actually type into E.164.
//
// Accepts "13812345678", "(86)13812345678", "008613812345678",
// "+86 138 1234 5678" and "8613812345678". A bare eleven-digit number is read
// as a mainland mobile number, which is the only case where guessing is
// safe: it is the format the registration form shows first.
//
// The result is what gets stored, hashed into the code and sent to the
// vendor, so it must be stable across calls. Anything that is not a
// recognisable number is returned as-is after stripping separators, letting
// ValidatePhone reject it.
func NormalizePhone(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		return ""
	}
	replacer := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "")
	value = replacer.Replace(value)

	if strings.HasPrefix(value, "+") {
		return "+" + onlyDigits(value[1:])
	}
	// "0086..." is the international prefix written with two leading zeros.
	if strings.HasPrefix(value, "00") {
		value = value[2:]
	}
	digits := onlyDigits(value)
	if digits == "" {
		return ""
	}
	switch {
	case strings.HasPrefix(digits, "86") && len(digits) == 13:
		return "+" + digits
	// A bare number of mainland length that starts with 1 is read as a
	// mainland attempt even when malformed, so the mobile-shape check rejects
	// it instead of waving it through as an international number. Explicitly
	// international numbers carry a "+" and never reach this branch.
	case digits[0] == '1' && len(digits) >= 8 && len(digits) <= 11:
		return "+86" + digits
	}
	return "+" + digits
}

// ValidatePhone reports whether a number can receive a verification SMS.
//
// Mainland numbers are held to the mobile-number shape; every other
// number only has to be plausible E.164, because the vendor is the authority
// on which international destinations it can reach.
func ValidatePhone(raw string) *APIError {
	value := NormalizePhone(raw)
	if value == "" || !e164Pattern.MatchString(value) {
		return NewAPIError("INVALID_PHONE", "Please enter a valid mobile phone number")
	}
	if strings.HasPrefix(value, "+86") {
		national := strings.TrimPrefix(value, "+86")
		if !mainlandMobilePattern.MatchString(national) {
			return NewAPIError("INVALID_PHONE", "Please enter a valid mainland mobile phone number")
		}
	}
	return nil
}

// MaskPhone drops the middle digits for logs and API responses.
func MaskPhone(raw string) string {
	value := NormalizePhone(raw)
	if value == "" {
		return ""
	}
	if len(value) <= 7 {
		return strings.Repeat("*", len(value))
	}
	return value[:len(value)-7] + "****" + value[len(value)-4:]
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
