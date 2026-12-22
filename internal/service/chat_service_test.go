package service

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/0906TechConsult/backend/internal/config"
)

func TestVerifyWhatsAppSignature(t *testing.T) {
	secret := "test-whatsapp-app-secret"
	svc := &AppService{
		cfg: &config.Config{
			WhatsApp: config.WhatsAppConfig{
				AppSecret: secret,
			},
		},
	}

	payload := []byte(`{"entry":[{"changes":[]}]}`)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(payload)
	validSig := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	if !svc.VerifyWhatsAppSignature(validSig, payload) {
		t.Fatalf("expected valid HMAC signature to pass")
	}
	if svc.VerifyWhatsAppSignature("sha256=deadbeef", payload) {
		t.Fatalf("expected invalid HMAC signature to fail")
	}
	if svc.VerifyWhatsAppSignature("invalid-format", payload) {
		t.Fatalf("expected malformed signature header to fail")
	}
}

func TestGenerateAutomatedConciergeReply(t *testing.T) {
	reply, escalate := generateAutomatedConciergeReply("Can you build a standalone mobile app?")
	if !escalate || !strings.Contains(strings.ToLower(reply), "ios") {
		t.Fatalf("expected mobile app concierge reply with escalation prompt, got: %q (escalate=%v)", reply, escalate)
	}

	reply, escalate = generateAutomatedConciergeReply("Hello")
	if escalate || reply == "" {
		t.Fatalf("expected general greeting without forced escalation, got: %q (escalate=%v)", reply, escalate)
	}
}
