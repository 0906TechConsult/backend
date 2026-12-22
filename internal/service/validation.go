package service

import (
	"net/mail"
	"regexp"
	"strings"
)

var (
	emailTLDRegex   = regexp.MustCompile(`^[a-zA-Z]{2,24}$`)
	phoneDigitsOnly = regexp.MustCompile(`^\+?[0-9]{10,15}$`)
	disposableHosts = map[string]struct{}{
		"example.com":       {},
		"example.org":       {},
		"example.net":       {},
		"test.com":          {},
		"invalid.com":       {},
		"mailinator.com":    {},
		"tempmail.com":      {},
		"10minutemail.com":  {},
		"guerrillamail.com": {},
		"yopmail.com":       {},
		"trashmail.com":     {},
		"fakeinbox.com":     {},
	}
)

// ValidateStrictEmail verifies RFC format, valid TLD, and rejects disposable/placeholder domains.
func ValidateStrictEmail(raw string) (string, string) {
	email := strings.ToLower(strings.TrimSpace(raw))
	if email == "" {
		return "", "email address is required"
	}
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email {
		return "", "please enter a valid email address"
	}
	parts := strings.Split(email, "@")
	if len(parts) != 2 {
		return "", "please enter a valid email address"
	}
	local, host := parts[0], parts[1]
	if len(local) < 2 || strings.Contains(host, "..") {
		return "", "please enter a valid email address"
	}
	if _, blocked := disposableHosts[host]; blocked {
		return "", "please use a real business or personal email address"
	}
	hostParts := strings.Split(host, ".")
	if len(hostParts) < 2 {
		return "", "email domain must include a valid extension"
	}
	tld := hostParts[len(hostParts)-1]
	if !emailTLDRegex.MatchString(tld) {
		return "", "email domain extension is invalid"
	}
	return email, ""
}

// ValidateStrictPhone validates international/Nigerian phone numbers (10-15 digits, rejecting dummy patterns).
func ValidateStrictPhone(raw string, required bool) (string, string) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		if required {
			return "", "phone or WhatsApp number is required"
		}
		return "", ""
	}
	cleaned := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "", ".", "").Replace(trimmed)
	if !phoneDigitsOnly.MatchString(cleaned) {
		return "", "enter a valid phone number (10–15 digits, e.g. +234 808 639 2101)"
	}
	digits := strings.TrimPrefix(cleaned, "+")
	if isDummyDigitSequence(digits) {
		return "", "please enter a genuine phone or WhatsApp number"
	}
	return cleaned, ""
}

func isDummyDigitSequence(digits string) bool {
	if len(digits) < 7 {
		return true
	}
	allSame := true
	for i := 1; i < len(digits); i++ {
		if digits[i] != digits[0] {
			allSame = false
			break
		}
	}
	if allSame {
		return true
	}
	return strings.Contains("01234567890123456789", digits) ||
		strings.Contains("98765432109876543210", digits)
}
