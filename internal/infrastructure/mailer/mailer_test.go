package mailer_test

import (
	"strings"
	"testing"

	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/0906TechConsult/backend/internal/infrastructure/mailer"
)

func TestRenderInquiryAckWithSignatureBannerAndFooter(t *testing.T) {
	inq := domain.Inquiry{
		ID:          "inq-001",
		InquiryType: domain.InquiryTypeInvestor,
		FullName:    "Ada Lovelace",
		Email:       "ada@example.com",
	}
	branding := &domain.EmailBranding{
		SenderName:        "Anthony Ukpai",
		SenderTitle:       "Managing Partner",
		SignatureImageURL: "https://cdn.0906tech.com/signatures/anthony-banner.png",
		LogoImageURL:      "https://cdn.0906tech.com/logo.png",
		CompanyName:       "0906 Technologies",
		CompanyLegalName:  "0906 Technologies Limited",
		ComplianceNote:    "NDPR & GDPR compliant data processing.",
		PrivacyPolicyURL:  "https://0906tech.com/privacy",
		UnsubscribeURL:    "https://0906tech.com/unsubscribe",
		SocialLinks:       map[string]string{"linkedin": "https://linkedin.com/company/0906"},
	}

	html, err := mailer.RenderInquiryAckWithBranding(inq, branding)
	if err != nil {
		t.Fatalf("RenderInquiryAckWithBranding failed: %v", err)
	}

	for _, want := range []string{
		"Warm regards,",
		"https://cdn.0906tech.com/signatures/anthony-banner.png",
		"https://cdn.0906tech.com/logo.png",
		"NDPR &amp; GDPR compliant data processing.",
		"https://0906tech.com/unsubscribe",
		"https://linkedin.com/company/0906",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("expected rendered email HTML to contain %q", want)
		}
	}
}
