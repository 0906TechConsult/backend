package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/0906TechConsult/backend/internal/config"
	"github.com/0906TechConsult/backend/internal/domain"
)

func testAppService(t *testing.T) *AppService {
	t.Helper()
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	return NewAppService(nil, nil, nil, cfg)
}

func TestSubmitInquiryValidation(t *testing.T) {
	svc := testAppService(t)
	ctx := context.Background()

	tests := []struct {
		name      string
		input     CreateInquiryInput
		wantField string
	}{
		{
			name: "invalid inquiry type",
			input: CreateInquiryInput{
				InquiryType: "unknown",
				FullName:    "Ada Lovelace",
				Email:       "ada@example.com",
				Message:     "Looking for enterprise digital systems.",
			},
			wantField: "inquiry_type",
		},
		{
			name: "short full name",
			input: CreateInquiryInput{
				InquiryType: domain.InquiryTypeTraining,
				FullName:    "A",
				Email:       "ada@example.com",
				Message:     "We would like to book corporate team training.",
			},
			wantField: "full_name",
		},
		{
			name: "invalid email",
			input: CreateInquiryInput{
				InquiryType: domain.InquiryTypeEnterpriseClient,
				FullName:    "Ada Lovelace",
				Email:       "not-an-email",
				Message:     "We need a modern customer portal.",
			},
			wantField: "email",
		},
		{
			name: "short message",
			input: CreateInquiryInput{
				InquiryType: domain.InquiryTypeGeneral,
				FullName:    "Ada Lovelace",
				Email:       "ada@example.com",
				Message:     "Hi",
			},
			wantField: "message",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.SubmitInquiry(ctx, tc.input, "127.0.0.1", "go-test")
			if err == nil {
				t.Fatalf("expected validation error for %s, got nil", tc.name)
			}
			var appErr *domain.AppError
			if !errors.As(err, &appErr) {
				t.Fatalf("expected *domain.AppError, got %T: %v", err, err)
			}
			if _, ok := appErr.Fields[tc.wantField]; !ok {
				t.Fatalf("expected field %q in %v", tc.wantField, appErr.Fields)
			}
		})
	}
}

func TestInquiryTypeTrainingValid(t *testing.T) {
	if !domain.InquiryTypeTraining.Valid() {
		t.Fatal("expected InquiryTypeTraining to be valid")
	}
}

func TestSubscribeValidation(t *testing.T) {
	svc := testAppService(t)
	ctx := context.Background()

	if _, err := svc.Subscribe(ctx, "bad-email", "general"); err == nil {
		t.Fatal("expected validation error for invalid email")
	}
	if _, err := svc.Subscribe(ctx, "   ", "investor"); err == nil {
		t.Fatal("expected validation error for empty email")
	}
}

func TestUpsertSiteSettingValidation(t *testing.T) {
	svc := testAppService(t)
	ctx := context.Background()

	if _, err := svc.UpsertSiteSetting(ctx, "Invalid Key!", json.RawMessage(`{"ok":true}`)); err == nil {
		t.Fatal("expected validation error for invalid setting key")
	}
	if _, err := svc.UpsertSiteSetting(ctx, "hero", json.RawMessage(`{invalid json`)); err == nil {
		t.Fatal("expected validation error for malformed JSON")
	}
}

func TestCreateProjectValidation(t *testing.T) {
	svc := testAppService(t)
	ctx := context.Background()

	if _, err := svc.CreateProject(ctx, ProjectInput{
		Slug:  "Invalid Slug",
		Title: "Test",
	}); err == nil {
		t.Fatal("expected validation error for missing summary")
	}

	if _, err := svc.CreateProject(ctx, ProjectInput{
		Slug:    "invalid slug!",
		Title:   "Valid Title",
		Summary: "Valid summary",
	}); err == nil {
		t.Fatal("expected validation error for invalid slug format")
	}

	if _, err := svc.CreateProject(ctx, ProjectInput{
		Slug:     "valid-slug",
		Title:    "Valid Title",
		Summary:  "Valid summary",
		Outcomes: json.RawMessage(`{bad json`),
	}); err == nil {
		t.Fatal("expected validation error for malformed outcomes JSON")
	}
}

func TestGetProjectBySlugValidation(t *testing.T) {
	svc := testAppService(t)
	ctx := context.Background()

	if _, err := svc.GetProjectBySlug(ctx, "not a valid slug!"); err == nil {
		t.Fatal("expected validation error for invalid project slug")
	}
}

func TestOnboardingAndCampaignValidation(t *testing.T) {
	svc := testAppService(t)
	ctx := context.Background()

	if _, err := svc.SubmitOnboarding(ctx, CreateOnboardingInput{
		CompanyName:  "A",
		ContactName:  "P",
		ContactEmail: "bad-email",
	}); err == nil {
		t.Fatal("expected validation error for invalid onboarding input")
	}

	if _, err := svc.ResolveOnboardingInvite(ctx, "short"); err == nil {
		t.Fatal("expected validation error for short invite token")
	}

	if _, err := svc.UpdateOnboardingStatus(ctx, "bad-uuid", domain.OnboardingActive); err == nil {
		t.Fatal("expected validation error for invalid onboarding uuid")
	}

	if _, err := svc.SendEmailCampaign(ctx, SendCampaignInput{
		Subject:         "Hi",
		AudienceSegment: "invalid-segment",
		Headline:        "H",
		Body:            "short",
		CTAURL:          "ftp://bad-url",
	}, ""); err == nil {
		t.Fatal("expected validation error for invalid campaign input")
	}

	if _, err := svc.CreateFinancialRecord(ctx, CreateFinancialInput{
		ClientName:  "A",
		Description: "X",
		AmountCents: -10,
		DueDate:     "invalid-date",
	}); err == nil {
		t.Fatal("expected validation error for invalid financial record input")
	}

	if _, err := svc.UpdateFinancialStatus(ctx, "not-a-uuid", domain.FinancialPaid); err == nil {
		t.Fatal("expected validation error for invalid financial record uuid")
	}
}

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

func TestVerifyMonitorPaystackStripeSignatures(t *testing.T) {
	svc := &AppService{
		cfg: &config.Config{
			Webhooks: config.WebhooksConfig{
				MonitorSecret:  "mon-secret",
				PaystackSecret: "psk-secret",
				StripeSecret:   "whsec-secret",
			},
		},
	}

	body := []byte(`{"event":"charge.success"}`)
	ts := fmt.Sprintf("%d", time.Now().UTC().Unix())

	// Monitor HMAC-SHA256
	monMac := hmac.New(sha256.New, []byte("mon-secret"))
	_, _ = monMac.Write([]byte(ts + "."))
	_, _ = monMac.Write(body)
	monSig := "sha256=" + hex.EncodeToString(monMac.Sum(nil))
	if !svc.VerifyMonitorSignature(monSig, ts, body) {
		t.Fatal("expected valid monitor HMAC signature")
	}
	if svc.VerifyMonitorSignature(monSig, "1000", body) {
		t.Fatal("expected expired monitor timestamp to fail")
	}

	// Paystack HMAC-SHA512
	pskMac := hmac.New(sha512.New, []byte("psk-secret"))
	_, _ = pskMac.Write(body)
	if !svc.VerifyPaystackSignature(hex.EncodeToString(pskMac.Sum(nil)), body) {
		t.Fatal("expected valid paystack HMAC signature")
	}

	// Stripe HMAC-SHA256
	strMac := hmac.New(sha256.New, []byte("whsec-secret"))
	_, _ = strMac.Write([]byte(ts + "."))
	_, _ = strMac.Write(body)
	strSig := fmt.Sprintf("t=%s,v1=%s", ts, hex.EncodeToString(strMac.Sum(nil)))
	if !svc.VerifyStripeSignature(strSig, body) {
		t.Fatal("expected valid stripe HMAC signature")
	}
}
