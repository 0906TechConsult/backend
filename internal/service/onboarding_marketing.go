package service

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"html/template"
	"net/mail"
	"strings"
	"time"

	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/google/uuid"
)

// CreateOnboardingInput holds validated fields for client onboarding registration.
type CreateOnboardingInput struct {
	InviteToken    string          `json:"invite_token"`
	CompanyName    string          `json:"company_name"`
	Industry       string          `json:"industry"`
	Website        string          `json:"website"`
	ContactName    string          `json:"contact_name"`
	ContactEmail   string          `json:"contact_email"`
	ContactPhone   string          `json:"contact_phone"`
	Location       string          `json:"location"`
	ProjectScope   json.RawMessage `json:"project_scope"`
	Goals          string          `json:"goals"`
	Timeline       string          `json:"timeline"`
	BudgetTier     string          `json:"budget_tier"`
	MarketingOptIn bool            `json:"marketing_opt_in"`
}

// CreateInviteInput holds validated fields for generating a client onboarding invite link.
type CreateInviteInput struct {
	CompanyName  string          `json:"company_name"`
	ContactEmail string          `json:"contact_email"`
	PresetScope  json.RawMessage `json:"preset_scope"`
	Notes        string          `json:"notes"`
	ExpiresDays  int             `json:"expires_days"`
}

// SendCampaignInput holds validated fields for queuing an email campaign.
type SendCampaignInput struct {
	Subject           string   `json:"subject"`
	AudienceSegment   string   `json:"audience_segment"`
	LayoutStyle       string   `json:"layout_style"`
	Eyebrow           string   `json:"eyebrow"`
	HeroImageURL      string   `json:"hero_image_url"`
	SecondaryImageURL string   `json:"secondary_image_url"`
	SecondaryCaption  string   `json:"secondary_caption"`
	Headline          string   `json:"headline"`
	Body              string   `json:"body"`
	Highlights        []string `json:"highlights"`
	CustomRecipients  []string `json:"custom_recipients"`
	CTALabel          string   `json:"cta_label"`
	CTAURL            string   `json:"cta_url"`
}

var campaignEmailTmpl = template.Must(template.New("campaign").Parse(`<!DOCTYPE html>
<html lang="en">
<body style="margin:0;padding:24px;background:#eef0f4;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,sans-serif;color:#0f172a;">
  <table role="presentation" width="100%" cellspacing="0" cellpadding="0" style="max-width:640px;margin:0 auto;background:#ffffff;border:1px solid #e2e8f0;border-radius:18px;overflow:hidden;">
    <tr>
      <td style="padding:22px 32px;background:#080a08;color:#f8fafc;">
        <table role="presentation" width="100%" cellspacing="0" cellpadding="0">
          <tr>
            <td style="font-family:monospace;font-size:12px;letter-spacing:2.4px;font-weight:700;color:#ffffff;">0906 TECHNOLOGIES</td>
            <td align="right" style="font-family:monospace;font-size:10px;letter-spacing:1.4px;color:#94a3b8;text-transform:uppercase;">Software &amp; IT Consultancy</td>
          </tr>
        </table>
      </td>
    </tr>
    {{if .HeroImageURL}}
    <tr>
      <td style="padding:0;">
        <img src="{{.HeroImageURL}}" alt="{{.Headline}}" style="display:block;width:100%;max-height:300px;object-fit:cover;border-bottom:1px solid #e2e8f0;" />
      </td>
    </tr>
    {{end}}
    <tr>
      <td style="padding:32px 32px 24px;">
        {{if .Eyebrow}}
        <p style="margin:0 0 10px;font-family:monospace;font-size:11px;letter-spacing:1.8px;text-transform:uppercase;color:#2563eb;font-weight:700;">{{.Eyebrow}}</p>
        {{end}}
        <h1 style="margin:0 0 16px;font-size:26px;line-height:1.22;color:#0f172a;font-weight:700;letter-spacing:-0.02em;">{{.Headline}}</h1>
        <p style="margin:0 0 20px;font-size:15px;line-height:1.7;color:#334155;white-space:pre-line;">{{.Body}}</p>
        {{if .SecondaryImageURL}}
        <table role="presentation" width="100%" cellspacing="0" cellpadding="0" style="margin:22px 0;border:1px solid #e2e8f0;border-radius:12px;overflow:hidden;background:#f8fafc;">
          <tr>
            <td style="padding:0;">
              <img src="{{.SecondaryImageURL}}" alt="{{.SecondaryCaption}}" style="display:block;width:100%;max-height:220px;object-fit:cover;" />
            </td>
          </tr>
          {{if .SecondaryCaption}}
          <tr>
            <td style="padding:12px 16px;font-size:12px;line-height:1.5;color:#475569;border-top:1px solid #e2e8f0;">{{.SecondaryCaption}}</td>
          </tr>
          {{end}}
        </table>
        {{end}}
        {{if .Highlights}}
        <div style="margin:22px 0;padding:18px 22px;border-radius:12px;background:#f8fafc;border-left:3px solid #2563eb;">
          <p style="margin:0 0 10px;font-family:monospace;font-size:10px;letter-spacing:1.5px;text-transform:uppercase;color:#64748b;font-weight:700;">Key Takeaways</p>
          <ul style="margin:0;padding-left:18px;color:#1e293b;font-size:14px;line-height:1.65;">
            {{range .Highlights}}<li style="margin-bottom:6px;">{{.}}</li>{{end}}
          </ul>
        </div>
        {{end}}
        {{if and .CTALabel .CTAURL}}
        <p style="margin:26px 0 6px;">
          <a href="{{.CTAURL}}" style="display:inline-block;padding:13px 26px;border-radius:999px;background:#2563eb;color:#ffffff;font-weight:600;font-size:14px;text-decoration:none;">{{.CTALabel}} &rarr;</a>
        </p>
        {{end}}
      </td>
    </tr>
    <tr>
      <td style="padding:22px 32px;border-top:1px solid #e2e8f0;background:#0f172a;color:#cbd5e1;">
        <table role="presentation" width="100%" cellspacing="0" cellpadding="0">
          <tr>
            <td style="font-size:12px;line-height:1.6;color:#94a3b8;">
              <strong style="color:#ffffff;">0906 Technologies</strong><br />
              Lagos State, Nigeria &bull; hello@0906tech.com
            </td>
            <td align="right" style="vertical-align:middle;">
              <a href="https://0906tech.com" style="display:inline-block;margin-left:8px;padding:6px 10px;border-radius:6px;background:#1e293b;color:#e2e8f0;font-family:monospace;font-size:10px;text-decoration:none;">WEB</a>
              <a href="https://www.linkedin.com" style="display:inline-block;margin-left:6px;padding:6px 10px;border-radius:6px;background:#1e293b;color:#e2e8f0;font-family:monospace;font-size:10px;text-decoration:none;">IN</a>
              <a href="https://x.com" style="display:inline-block;margin-left:6px;padding:6px 10px;border-radius:6px;background:#1e293b;color:#e2e8f0;font-family:monospace;font-size:10px;text-decoration:none;">X</a>
              <a href="https://instagram.com" style="display:inline-block;margin-left:6px;padding:6px 10px;border-radius:6px;background:#1e293b;color:#e2e8f0;font-family:monospace;font-size:10px;text-decoration:none;">IG</a>
            </td>
          </tr>
        </table>
      </td>
    </tr>
  </table>
</body>
</html>`))

// SubmitOnboarding validates and persists a client onboarding registration.
func (s *AppService) SubmitOnboarding(ctx context.Context, in CreateOnboardingInput) (*domain.ClientOnboarding, error) {
	fields := make(map[string]string)

	in.CompanyName = strings.TrimSpace(in.CompanyName)
	in.ContactName = strings.TrimSpace(in.ContactName)
	in.ContactEmail = strings.ToLower(strings.TrimSpace(in.ContactEmail))
	in.InviteToken = strings.TrimSpace(in.InviteToken)
	in.Goals = strings.TrimSpace(in.Goals)

	if len(in.CompanyName) < 2 || len(in.CompanyName) > 140 {
		fields["company_name"] = "must be between 2 and 140 characters"
	}
	if len(in.ContactName) < 2 || len(in.ContactName) > 120 {
		fields["contact_name"] = "must be between 2 and 120 characters"
	}
	if cleanEmail, errMsg := ValidateStrictEmail(in.ContactEmail); errMsg != "" {
		fields["contact_email"] = errMsg
	} else {
		in.ContactEmail = cleanEmail
	}
	if cleanPhone, errMsg := ValidateStrictPhone(in.ContactPhone, false); errMsg != "" {
		fields["contact_phone"] = errMsg
	} else {
		in.ContactPhone = cleanPhone
	}
	if len(in.ProjectScope) == 0 {
		in.ProjectScope = json.RawMessage(`[]`)
	} else if !json.Valid(in.ProjectScope) {
		fields["project_scope"] = "must be valid JSON"
	}

	if len(fields) > 0 {
		return nil, domain.NewValidationError("invalid client onboarding payload", fields)
	}

	ob := &domain.ClientOnboarding{
		InviteToken:    in.InviteToken,
		CompanyName:    in.CompanyName,
		Industry:       strings.TrimSpace(in.Industry),
		Website:        strings.TrimSpace(in.Website),
		ContactName:    in.ContactName,
		ContactEmail:   in.ContactEmail,
		ContactPhone:   strings.TrimSpace(in.ContactPhone),
		Location:       strings.TrimSpace(in.Location),
		ProjectScope:   in.ProjectScope,
		Goals:          in.Goals,
		Timeline:       strings.TrimSpace(in.Timeline),
		BudgetTier:     strings.TrimSpace(in.BudgetTier),
		MarketingOptIn: in.MarketingOptIn,
		Status:         domain.OnboardingPending,
	}

	if err := s.store.CreateClientOnboarding(ctx, ob); err != nil {
		return nil, err
	}

	if ob.MarketingOptIn {
		_, _ = s.store.UpsertSubscriber(ctx, ob.ContactEmail, "enterprise")
	}

	return ob, nil
}

// CreateOnboardingInvite generates a time-limited onboarding invite token.
func (s *AppService) CreateOnboardingInvite(ctx context.Context, in CreateInviteInput, actorID string) (*domain.OnboardingInvite, error) {
	in.CompanyName = strings.TrimSpace(in.CompanyName)
	in.ContactEmail = strings.ToLower(strings.TrimSpace(in.ContactEmail))
	in.Notes = strings.TrimSpace(in.Notes)

	if in.ContactEmail != "" {
		if _, err := mail.ParseAddress(in.ContactEmail); err != nil {
			return nil, domain.NewValidationError("invalid contact_email", map[string]string{"contact_email": "must be a valid email"})
		}
	}
	if len(in.PresetScope) == 0 {
		in.PresetScope = json.RawMessage(`[]`)
	} else if !json.Valid(in.PresetScope) {
		return nil, domain.NewValidationError("invalid preset_scope", map[string]string{"preset_scope": "must be valid JSON"})
	}

	days := in.ExpiresDays
	if days <= 0 || days > 90 {
		days = 14
	}

	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return nil, err
	}
	token := base64.RawURLEncoding.EncodeToString(buf)

	var createdBy *string
	if _, err := uuid.Parse(actorID); err == nil {
		createdBy = &actorID
	}

	inv := &domain.OnboardingInvite{
		Token:        token,
		CompanyName:  in.CompanyName,
		ContactEmail: in.ContactEmail,
		PresetScope:  in.PresetScope,
		Notes:        in.Notes,
		ExpiresAt:    time.Now().UTC().Add(time.Duration(days) * 24 * time.Hour),
		CreatedBy:    createdBy,
	}
	if err := s.store.CreateOnboardingInvite(ctx, inv); err != nil {
		return nil, err
	}
	return inv, nil
}

// ResolveOnboardingInvite validates an onboarding invite token and checks expiration.
func (s *AppService) ResolveOnboardingInvite(ctx context.Context, token string) (*domain.OnboardingInvite, error) {
	token = strings.TrimSpace(token)
	if len(token) < 8 || len(token) > 128 {
		return nil, domain.NewValidationError("invalid invite token", map[string]string{"token": "invalid token format"})
	}
	inv, err := s.store.GetOnboardingInviteByToken(ctx, token)
	if err != nil {
		return nil, err
	}
	if time.Now().UTC().After(inv.ExpiresAt) {
		return nil, domain.NewValidationError("this onboarding link has expired", map[string]string{"token": "expired"})
	}
	return inv, nil
}

// ListOnboardingInvites returns paginated onboarding invite tokens.
func (s *AppService) ListOnboardingInvites(ctx context.Context, limit, offset int) ([]domain.OnboardingInvite, error) {
	return s.store.ListOnboardingInvites(ctx, limit, offset)
}

// ListClientOnboardings returns paginated client onboarding registrations.
func (s *AppService) ListClientOnboardings(ctx context.Context, status string, limit, offset int) ([]domain.ClientOnboarding, error) {
	return s.store.ListClientOnboardings(ctx, status, limit, offset)
}

// DeleteClientOnboarding permanently removes a client onboarding record.
func (s *AppService) DeleteClientOnboarding(ctx context.Context, id string) error {
	if _, err := uuid.Parse(id); err != nil {
		return domain.NewValidationError("invalid onboarding id", map[string]string{"id": "must be a valid UUID"})
	}
	return s.store.DeleteClientOnboarding(ctx, id)
}

// UpdateOnboardingStatus updates a client onboarding status and emits an activation outbox event when active.
func (s *AppService) UpdateOnboardingStatus(ctx context.Context, id string, status domain.OnboardingStatus) (*domain.ClientOnboarding, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, domain.NewValidationError("invalid onboarding id", map[string]string{"id": "must be a valid UUID"})
	}
	if !status.Valid() {
		return nil, domain.NewValidationError("invalid onboarding status", map[string]string{"status": "must be pending, reviewing, active, or completed"})
	}
	ob, err := s.store.UpdateOnboardingStatus(ctx, id, status)
	if err != nil {
		return nil, err
	}
	if status == domain.OnboardingActive {
		_ = s.store.EmitOutboxEvent(ctx, "client_onboarding", ob.ID, "onboarding.activated", ob)
	}
	return ob, nil
}

// RecordAdminAudit records an immutable audit log entry for administrative mutations.
func (s *AppService) RecordAdminAudit(ctx context.Context, actorID, action, resourceType, resourceID, ip, ua string, changes any) {
	_ = s.store.RecordAuditLog(ctx, actorID, action, resourceType, resourceID, ip, ua, changes)
}

// SendEmailCampaign validates and queues an email campaign for asynchronous outbox delivery.
func (s *AppService) SendEmailCampaign(ctx context.Context, in SendCampaignInput, actorID string) (*domain.EmailCampaign, error) {
	fields := make(map[string]string)

	in.Subject = strings.TrimSpace(in.Subject)
	in.Eyebrow = strings.TrimSpace(in.Eyebrow)
	in.HeroImageURL = strings.TrimSpace(in.HeroImageURL)
	in.Headline = strings.TrimSpace(in.Headline)
	in.Body = strings.TrimSpace(in.Body)
	in.AudienceSegment = strings.ToLower(strings.TrimSpace(in.AudienceSegment))
	in.CTALabel = strings.TrimSpace(in.CTALabel)
	in.CTAURL = strings.TrimSpace(in.CTAURL)

	cleanHighlights := make([]string, 0, len(in.Highlights))
	for _, h := range in.Highlights {
		if t := strings.TrimSpace(h); t != "" {
			cleanHighlights = append(cleanHighlights, t)
		}
	}
	in.Highlights = cleanHighlights

	if len(in.Subject) < 3 || len(in.Subject) > 160 {
		fields["subject"] = "must be between 3 and 160 characters"
	}
	if len(in.Headline) < 3 || len(in.Headline) > 160 {
		fields["headline"] = "must be between 3 and 160 characters"
	}
	if len(in.Body) < 10 {
		fields["body"] = "must be at least 10 characters"
	}
	if in.HeroImageURL != "" && !strings.HasPrefix(in.HeroImageURL, "https://") && !strings.HasPrefix(in.HeroImageURL, "http://") && !strings.HasPrefix(in.HeroImageURL, "/") {
		fields["hero_image_url"] = "must be an absolute URL or site path"
	}
	switch in.AudienceSegment {
	case "all", "investor", "founder", "enterprise", "general", "custom":
	default:
		fields["audience_segment"] = "must be all, investor, founder, enterprise, general, or custom"
	}
	if in.CTAURL != "" && !strings.HasPrefix(in.CTAURL, "https://") && !strings.HasPrefix(in.CTAURL, "http://") {
		fields["cta_url"] = "must start with http:// or https://"
	}
	if len(fields) > 0 {
		return nil, domain.NewValidationError("invalid campaign payload", fields)
	}

	var rendered bytes.Buffer
	if err := campaignEmailTmpl.Execute(&rendered, in); err != nil {
		return nil, err
	}
	htmlBody := rendered.String()

	recipientMap := make(map[string]struct{})
	if in.AudienceSegment != "custom" {
		recipients, err := s.store.ListMarketingRecipients(ctx, in.AudienceSegment)
		if err != nil {
			return nil, err
		}
		for _, r := range recipients {
			recipientMap[strings.ToLower(strings.TrimSpace(r))] = struct{}{}
		}
	}
	for _, rawEmail := range in.CustomRecipients {
		if clean, errMsg := ValidateStrictEmail(rawEmail); errMsg == "" {
			recipientMap[clean] = struct{}{}
		}
	}

	var sentBy *string
	if _, err := uuid.Parse(actorID); err == nil {
		sentBy = &actorID
	}

	campaign := &domain.EmailCampaign{
		Subject:         in.Subject,
		AudienceSegment: in.AudienceSegment,
		Headline:        in.Headline,
		BodyHTML:        htmlBody,
		CTALabel:        in.CTALabel,
		CTAURL:          in.CTAURL,
		RecipientCount:  len(recipientMap),
		Status:          "queued",
		SentBy:          sentBy,
	}
	if err := s.store.CreateEmailCampaignWithOutbox(ctx, campaign); err != nil {
		return nil, err
	}
	return campaign, nil
}

// ListEmailCampaigns returns paginated email campaigns.
func (s *AppService) ListEmailCampaigns(ctx context.Context, limit, offset int) ([]domain.EmailCampaign, error) {
	return s.store.ListEmailCampaigns(ctx, limit, offset)
}

// SendTestCampaignEmail renders a campaign draft and delivers a single preview email via SMTP.
func (s *AppService) SendTestCampaignEmail(ctx context.Context, toEmail string, in SendCampaignInput) error {
	cleanEmail, errMsg := ValidateStrictEmail(toEmail)
	if errMsg != "" {
		return domain.NewValidationError(errMsg, map[string]string{"to_email": errMsg})
	}
	in.Subject = strings.TrimSpace(in.Subject)
	in.Headline = strings.TrimSpace(in.Headline)
	in.Body = strings.TrimSpace(in.Body)
	if len(in.Subject) < 3 || len(in.Headline) < 3 || len(in.Body) < 10 {
		return domain.NewValidationError("subject, headline, and body are required to send a test email", nil)
	}
	var rendered bytes.Buffer
	if err := campaignEmailTmpl.Execute(&rendered, in); err != nil {
		return err
	}
	return s.sendTransactionalEmail(ctx, cleanEmail, "[PREVIEW] "+in.Subject, rendered.String())
}

// BulkImportSubscribers validates and upserts a batch of marketing contacts.
func (s *AppService) BulkImportSubscribers(ctx context.Context, emails []string, subscriberType string) (int, int, error) {
	valid := make([]string, 0, len(emails))
	seen := make(map[string]struct{})
	skipped := 0
	for _, raw := range emails {
		clean, errMsg := ValidateStrictEmail(raw)
		if errMsg != "" {
			skipped++
			continue
		}
		if _, exists := seen[clean]; exists {
			continue
		}
		seen[clean] = struct{}{}
		valid = append(valid, clean)
	}
	imported, err := s.store.BulkUpsertSubscribers(ctx, valid, strings.ToLower(strings.TrimSpace(subscriberType)))
	if err != nil {
		return 0, skipped, err
	}
	return imported, skipped, nil
}

// CreateFinancialInput holds validated fields for creating an invoice record.
type CreateFinancialInput struct {
	ClientName  string                 `json:"client_name"`
	Description string                 `json:"description"`
	Currency    string                 `json:"currency"`
	AmountCents int64                  `json:"amount_cents"`
	Status      domain.FinancialStatus `json:"status"`
	DueDate     string                 `json:"due_date"`
}

// CreateFinancialRecord validates and persists a new financial invoice record.
func (s *AppService) CreateFinancialRecord(ctx context.Context, in CreateFinancialInput) (*domain.FinancialRecord, error) {
	fields := make(map[string]string)

	in.ClientName = strings.TrimSpace(in.ClientName)
	in.Description = strings.TrimSpace(in.Description)
	in.Currency = strings.ToUpper(strings.TrimSpace(in.Currency))
	in.DueDate = strings.TrimSpace(in.DueDate)

	if len(in.ClientName) < 2 {
		fields["client_name"] = "must be at least 2 characters"
	}
	if len(in.Description) < 3 {
		fields["description"] = "must be at least 3 characters"
	}
	switch in.Currency {
	case "NGN", "USD", "GBP", "EUR":
	case "":
		in.Currency = "NGN"
	default:
		fields["currency"] = "must be NGN, USD, GBP, or EUR"
	}
	if in.AmountCents <= 0 {
		fields["amount_cents"] = "must be greater than zero"
	}
	if in.Status == "" {
		in.Status = domain.FinancialPending
	} else if !in.Status.Valid() {
		fields["status"] = "must be paid, pending, or overdue"
	}
	if _, err := time.Parse("2006-01-02", in.DueDate); err != nil {
		fields["due_date"] = "must be YYYY-MM-DD"
	}
	if len(fields) > 0 {
		return nil, domain.NewValidationError("invalid financial record payload", fields)
	}

	invNum := "INV-" + strings.ToUpper(uuid.NewString()[:8])
	rec := &domain.FinancialRecord{
		InvoiceNumber: invNum,
		ClientName:    in.ClientName,
		Description:   in.Description,
		Currency:      in.Currency,
		AmountCents:   in.AmountCents,
		Status:        in.Status,
		DueDate:       in.DueDate,
	}
	if err := s.store.CreateFinancialRecord(ctx, rec); err != nil {
		return nil, err
	}
	return rec, nil
}

// ListFinancialRecords returns paginated financial records filtered by status.
func (s *AppService) ListFinancialRecords(ctx context.Context, status string, limit, offset int) ([]domain.FinancialRecord, error) {
	return s.store.ListFinancialRecords(ctx, status, limit, offset)
}

// UpdateFinancialStatus updates the payment status of a financial invoice record.
func (s *AppService) UpdateFinancialStatus(ctx context.Context, id string, status domain.FinancialStatus) (*domain.FinancialRecord, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, domain.NewValidationError("invalid financial record id", map[string]string{"id": "must be a valid UUID"})
	}
	if !status.Valid() {
		return nil, domain.NewValidationError("invalid status", map[string]string{"status": "must be paid, pending, or overdue"})
	}
	return s.store.UpdateFinancialStatus(ctx, id, status)
}
