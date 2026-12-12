package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/0906TechConsult/backend/internal/config"
	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/0906TechConsult/backend/internal/service"
)

func testAppService(t *testing.T) *service.AppService {
	t.Helper()
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	return service.NewAppService(nil, nil, nil, cfg)
}

func TestSubmitInquiryValidation(t *testing.T) {
	svc := testAppService(t)
	ctx := context.Background()

	tests := []struct {
		name      string
		input     service.CreateInquiryInput
		wantField string
	}{
		{
			name: "invalid inquiry type",
			input: service.CreateInquiryInput{
				InquiryType: "unknown",
				FullName:    "Ada Lovelace",
				Email:       "ada@example.com",
				Message:     "Looking for enterprise digital systems.",
			},
			wantField: "inquiry_type",
		},
		{
			name: "short full name",
			input: service.CreateInquiryInput{
				InquiryType: domain.InquiryTypeTraining,
				FullName:    "A",
				Email:       "ada@example.com",
				Message:     "We would like to book corporate team training.",
			},
			wantField: "full_name",
		},
		{
			name: "invalid email",
			input: service.CreateInquiryInput{
				InquiryType: domain.InquiryTypeEnterpriseClient,
				FullName:    "Ada Lovelace",
				Email:       "not-an-email",
				Message:     "We need a modern customer portal.",
			},
			wantField: "email",
		},
		{
			name: "short message",
			input: service.CreateInquiryInput{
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

	if _, err := svc.CreateProject(ctx, service.ProjectInput{
		Slug:  "Invalid Slug",
		Title: "Test",
	}); err == nil {
		t.Fatal("expected validation error for missing summary")
	}

	if _, err := svc.CreateProject(ctx, service.ProjectInput{
		Slug:    "invalid slug!",
		Title:   "Valid Title",
		Summary: "Valid summary",
	}); err == nil {
		t.Fatal("expected validation error for invalid slug format")
	}

	if _, err := svc.CreateProject(ctx, service.ProjectInput{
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

	if _, err := svc.SubmitOnboarding(ctx, service.CreateOnboardingInput{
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

	if _, err := svc.SendEmailCampaign(ctx, service.SendCampaignInput{
		Subject:         "Hi",
		AudienceSegment: "invalid-segment",
		Headline:        "H",
		Body:            "short",
		CTAURL:          "ftp://bad-url",
	}, ""); err == nil {
		t.Fatal("expected validation error for invalid campaign input")
	}

	if _, err := svc.CreateFinancialRecord(ctx, service.CreateFinancialInput{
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
