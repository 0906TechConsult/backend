package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/0906TechConsult/backend/internal/infrastructure/reports"
	"github.com/0906TechConsult/backend/internal/repository/postgres"
	"github.com/0906TechConsult/backend/internal/security"
	"github.com/google/uuid"
)

// VerifyMonitorSignature validates HMAC-SHA256 and 5-minute replay window for the standalone Monitor service.
func (s *AppService) VerifyMonitorSignature(sigHeader, tsHeader string, body []byte) bool {
	secret := strings.TrimSpace(s.cfg.Webhooks.MonitorSecret)
	if secret == "" {
		return false
	}
	ts, err := strconv.ParseInt(strings.TrimSpace(tsHeader), 10, 64)
	if err != nil {
		return false
	}
	if math.Abs(float64(time.Now().UTC().Unix()-ts)) > 300 {
		return false
	}
	sigHex := strings.TrimPrefix(strings.TrimSpace(sigHeader), "sha256=")
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(tsHeader + "."))
	_, _ = mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))
	return subtle.ConstantTimeCompare([]byte(sigHex), []byte(expected)) == 1
}

// VerifyPaystackSignature validates x-paystack-signature (HMAC-SHA512).
func (s *AppService) VerifyPaystackSignature(sigHeader string, body []byte) bool {
	secret := strings.TrimSpace(s.cfg.Webhooks.PaystackSecret)
	if secret == "" || sigHeader == "" {
		return false
	}
	mac := hmac.New(sha512.New, []byte(secret))
	_, _ = mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))
	return subtle.ConstantTimeCompare([]byte(strings.TrimSpace(sigHeader)), []byte(expected)) == 1
}

// VerifyStripeSignature validates Stripe-Signature (t=...,v1=...).
func (s *AppService) VerifyStripeSignature(sigHeader string, body []byte) bool {
	secret := strings.TrimSpace(s.cfg.Webhooks.StripeSecret)
	if secret == "" || sigHeader == "" {
		return false
	}
	var ts string
	var v1s []string
	for _, part := range strings.Split(sigHeader, ",") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch kv[0] {
		case "t":
			ts = kv[1]
		case "v1":
			v1s = append(v1s, kv[1])
		}
	}
	if ts == "" || len(v1s) == 0 {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(ts + "."))
	_, _ = mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))
	for _, sig := range v1s {
		if subtle.ConstantTimeCompare([]byte(sig), []byte(expected)) == 1 {
			return true
		}
	}
	return false
}

// VerifyGitHubSignature validates X-Hub-Signature-256 (sha256=...).
func (s *AppService) VerifyGitHubSignature(sigHeader string, body []byte) bool {
	secret := strings.TrimSpace(s.cfg.Webhooks.GitHubSecret)
	if secret == "" || !strings.HasPrefix(sigHeader, "sha256=") {
		return false
	}
	sigHex := strings.TrimPrefix(sigHeader, "sha256=")
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))
	return subtle.ConstantTimeCompare([]byte(sigHex), []byte(expected)) == 1
}

// MonitorEventInput represents an inbound probe or telemetry event from the Monitor service.
type MonitorEventInput struct {
	EventType        string  `json:"event_type"` // platform.down | platform.recovered | platform.metrics
	PlatformID       string  `json:"platform_id"`
	Severity         string  `json:"severity"`
	Title            string  `json:"title"`
	Reason           string  `json:"reason"`
	UptimePct        float64 `json:"uptime_pct"`
	AvgLatencyMs     int     `json:"avg_latency_ms"`
	P95LatencyMs     int     `json:"p95_latency_ms"`
	ChecksTotal      int     `json:"checks_total"`
	ChecksFailed     int     `json:"checks_failed"`
	DBStorageMB      float64 `json:"db_storage_mb"`
	MediaStorageMB   float64 `json:"media_storage_mb"`
	BandwidthGB      float64 `json:"bandwidth_gb"`
	RequestsServed   int64   `json:"requests_served"`
	BackupsCompleted int     `json:"backups_completed"`
	EmailsSent       int     `json:"emails_sent"`
}

// HandleMonitorEvent ingests probe/telemetry events from the standalone Monitor service.
func (s *AppService) HandleMonitorEvent(ctx context.Context, in MonitorEventInput) error {
	if _, err := uuid.Parse(in.PlatformID); err != nil {
		return domain.NewValidationError("invalid platform_id", nil)
	}
	platform, err := s.store.GetManagedPlatformByID(ctx, in.PlatformID)
	if err != nil {
		return err
	}

	switch in.EventType {
	case "platform.down":
		sev := domain.SeverityP1
		if in.Severity == string(domain.SeverityP2) || in.Severity == string(domain.SeverityP3) {
			sev = domain.IncidentSeverity(in.Severity)
		}
		title := strings.TrimSpace(in.Title)
		if title == "" {
			title = fmt.Sprintf("%s is currently unreachable", platform.ClientName)
		}
		reason := strings.TrimSpace(in.Reason)
		if reason == "" {
			reason = "Automated health probes detected consecutive connection failures."
		}
		ticket := &domain.IncidentTicket{
			TicketNumber: fmt.Sprintf("INC-%s-%s", time.Now().UTC().Format("20060102"), strings.ToUpper(uuid.NewString()[:6])),
			PlatformID:   platform.ID,
			Severity:     sev,
			Status:       domain.IncidentOpen,
			Title:        title,
			Reason:       reason,
		}
		if err := s.store.CreateIncidentWithOutbox(ctx, ticket, platform.AlertEmails, platform.ClientName, platform.BaseURL); err != nil {
			return err
		}
	case "platform.recovered":
		if _, err := s.store.ResolveOpenIncidentsWithOutbox(ctx, platform.ID, platform.ClientName, platform.BaseURL, platform.AlertEmails); err != nil {
			return err
		}
	case "platform.metrics":
		m := &domain.PlatformMetricsDaily{
			PlatformID:       platform.ID,
			MetricDate:       time.Now().UTC(),
			UptimePct:        in.UptimePct,
			AvgLatencyMs:     in.AvgLatencyMs,
			P95LatencyMs:     in.P95LatencyMs,
			ChecksTotal:      in.ChecksTotal,
			ChecksFailed:     in.ChecksFailed,
			DBStorageMB:      in.DBStorageMB,
			MediaStorageMB:   in.MediaStorageMB,
			BandwidthGB:      in.BandwidthGB,
			RequestsServed:   in.RequestsServed,
			BackupsCompleted: in.BackupsCompleted,
			EmailsSent:       in.EmailsSent,
		}
		if err := s.store.UpsertPlatformDailyMetrics(ctx, m); err != nil {
			return err
		}
	default:
		return domain.NewValidationError("unsupported monitor event_type", nil)
	}

	if s.redis != nil {
		payload, _ := json.Marshal(in)
		_ = s.redis.Publish(ctx, "ops:platform:"+platform.ID, payload)
		_ = s.redis.Publish(ctx, "ops:admin", payload)
	}
	return nil
}

// CreatePlatformInput defines the payload for registering a managed client platform.
type CreatePlatformInput struct {
	ClientName       string   `json:"client_name"`
	ProjectID        *string  `json:"project_id"`
	BaseURL          string   `json:"base_url"`
	HealthPath       string   `json:"health_path"`
	ProbeIntervalSec int      `json:"probe_interval_sec"`
	AlertEmails      []string `json:"alert_emails"`
}

// CreatePlatformResult returns the created platform and its one-time portal token.
type CreatePlatformResult struct {
	Platform    *domain.ManagedPlatform `json:"platform"`
	PortalToken string                  `json:"portal_token"`
}

// CreateManagedPlatform registers a new managed client platform and generates its portal token.
func (s *AppService) CreateManagedPlatform(ctx context.Context, in CreatePlatformInput) (*CreatePlatformResult, error) {
	in.ClientName = strings.TrimSpace(in.ClientName)
	in.BaseURL = strings.TrimSpace(in.BaseURL)
	if in.ClientName == "" || (!strings.HasPrefix(in.BaseURL, "https://") && !strings.HasPrefix(in.BaseURL, "http://")) {
		return nil, domain.NewValidationError("client_name and valid http/https base_url are required", nil)
	}
	if in.HealthPath == "" {
		in.HealthPath = "/healthz"
	}
	if in.ProbeIntervalSec < 15 {
		in.ProbeIntervalSec = 60
	}

	portalToken, err := security.RandomToken(24)
	if err != nil {
		return nil, err
	}
	emailsRaw, _ := json.Marshal(in.AlertEmails)
	p := &domain.ManagedPlatform{
		ClientName:       in.ClientName,
		ProjectID:        in.ProjectID,
		BaseURL:          in.BaseURL,
		HealthPath:       in.HealthPath,
		ProbeIntervalSec: in.ProbeIntervalSec,
		PortalTokenHash:  security.HashToken(portalToken),
		AlertEmails:      emailsRaw,
		Status:           domain.PlatformHealthy,
	}
	if err := s.store.CreateManagedPlatform(ctx, p); err != nil {
		return nil, err
	}
	return &CreatePlatformResult{Platform: p, PortalToken: portalToken}, nil
}

// ListManagedPlatforms returns all managed client platforms.
func (s *AppService) ListManagedPlatforms(ctx context.Context) ([]domain.ManagedPlatform, error) {
	return s.store.ListManagedPlatforms(ctx)
}

// CreatePlanInput defines the payload for creating a subscription plan.
type CreatePlanInput struct {
	Slug            string   `json:"slug"`
	Name            string   `json:"name"`
	Currency        string   `json:"currency"`
	AmountCents     int64    `json:"amount_cents"`
	BillingInterval string   `json:"billing_interval"`
	Features        []string `json:"features"`
}

// CreateSubscriptionPlan creates a new billable subscription plan.
func (s *AppService) CreateSubscriptionPlan(ctx context.Context, in CreatePlanInput) (*domain.SubscriptionPlan, error) {
	in.Slug = strings.ToLower(strings.TrimSpace(in.Slug))
	in.Name = strings.TrimSpace(in.Name)
	if in.Slug == "" || in.Name == "" || in.AmountCents < 0 {
		return nil, domain.NewValidationError("slug, name, and non-negative amount_cents are required", nil)
	}
	if in.Currency == "" {
		in.Currency = "NGN"
	}
	if in.BillingInterval == "" {
		in.BillingInterval = "monthly"
	}
	featBytes, _ := json.Marshal(in.Features)
	p := &domain.SubscriptionPlan{
		Slug:            in.Slug,
		Name:            in.Name,
		Currency:        strings.ToUpper(in.Currency),
		AmountCents:     in.AmountCents,
		BillingInterval: in.BillingInterval,
		Features:        featBytes,
		IsActive:        true,
	}
	if err := s.store.CreateSubscriptionPlan(ctx, p); err != nil {
		return nil, err
	}
	return p, nil
}

// ListSubscriptionPlans returns all subscription plans.
func (s *AppService) ListSubscriptionPlans(ctx context.Context) ([]domain.SubscriptionPlan, error) {
	return s.store.ListSubscriptionPlans(ctx)
}

// CreateSubscriptionInput defines the payload for assigning a subscription to a client.
type CreateSubscriptionInput struct {
	ClientName             string   `json:"client_name"`
	ClientEmail            string   `json:"client_email"`
	PlanID                 *string  `json:"plan_id"`
	PlatformID             *string  `json:"platform_id"`
	Gateway                string   `json:"gateway"`
	ExternalSubscriptionID string   `json:"external_subscription_id"`
	EnabledFeatures        []string `json:"enabled_features"`
}

// CreateClientSubscription creates a new client subscription.
func (s *AppService) CreateClientSubscription(ctx context.Context, in CreateSubscriptionInput) (*domain.ClientSubscription, error) {
	in.ClientName = strings.TrimSpace(in.ClientName)
	in.ClientEmail = strings.ToLower(strings.TrimSpace(in.ClientEmail))
	if in.ClientName == "" {
		return nil, domain.NewValidationError("client_name is required", nil)
	}
	if _, err := mail.ParseAddress(in.ClientEmail); err != nil {
		return nil, domain.NewValidationError("valid client_email is required", nil)
	}
	if in.Gateway == "" {
		in.Gateway = "manual"
	}
	featBytes, _ := json.Marshal(in.EnabledFeatures)
	now := time.Now().UTC()
	sub := &domain.ClientSubscription{
		ClientName:             in.ClientName,
		ClientEmail:            in.ClientEmail,
		PlanID:                 in.PlanID,
		PlatformID:             in.PlatformID,
		Gateway:                in.Gateway,
		ExternalSubscriptionID: strings.TrimSpace(in.ExternalSubscriptionID),
		Status:                 domain.SubActive,
		EnabledFeatures:        featBytes,
		CurrentPeriodStart:     now,
		CurrentPeriodEnd:       now.Add(30 * 24 * time.Hour),
	}
	if err := s.store.CreateClientSubscription(ctx, sub); err != nil {
		return nil, err
	}
	return sub, nil
}

// ListClientSubscriptions returns all client subscriptions.
func (s *AppService) ListClientSubscriptions(ctx context.Context) ([]domain.ClientSubscription, error) {
	return s.store.ListClientSubscriptions(ctx)
}

// CreateApprovalRequest submits a governance approval request.
func (s *AppService) CreateApprovalRequest(ctx context.Context, req *postgres.ApprovalRequest) error {
	return s.store.CreateApprovalRequest(ctx, req)
}

// ListApprovalRequests returns governance approval requests.
func (s *AppService) ListApprovalRequests(ctx context.Context, status string, limit int) ([]postgres.ApprovalRequest, error) {
	return s.store.ListApprovalRequests(ctx, status, limit)
}

// ReviewApprovalRequest records a super_admin decision on a pending approval request.
// When a token_topup request is approved, it automatically credits the target platform's email token ledger.
func (s *AppService) ReviewApprovalRequest(ctx context.Context, id, reviewerID, decision, note string) (*postgres.ApprovalRequest, error) {
	res, err := s.store.ReviewApprovalRequest(ctx, id, reviewerID, decision, note)
	if err != nil {
		return nil, err
	}
	if decision == "approved" && res.ActionType == "token_topup" && res.TargetID != "" && len(res.Payload) > 0 {
		var p struct {
			Tokens int64 `json:"tokens"`
		}
		if err := json.Unmarshal(res.Payload, &p); err == nil && p.Tokens > 0 {
			if _, err := s.store.CreditPlatformTokens(ctx, res.TargetID, p.Tokens, res.ID, reviewerID); err != nil {
				return nil, err
			}
		}
	}
	return res, nil
}

// UpdateSubscriptionStatus lets Admins/Super Admins override subscription status (e.g. after bank transfer).
func (s *AppService) UpdateSubscriptionStatus(ctx context.Context, subID string, status domain.SubscriptionStatus) error {
	if _, err := uuid.Parse(subID); err != nil {
		return domain.NewValidationError("invalid subscription id", nil)
	}
	switch status {
	case domain.SubActive, domain.SubPastDue, domain.SubGracePeriod, domain.SubPaused, domain.SubCanceled, domain.SubTrialing:
	default:
		return domain.NewValidationError("invalid subscription status", nil)
	}
	return s.store.UpdateSubscriptionStatus(ctx, subID, status)
}

// LicenseStatusPayload is the HMAC-signed entitlement/retainer status served to client apps.
type LicenseStatusPayload struct {
	PlatformID      string   `json:"platform_id"`
	Status          string   `json:"status"`
	BannerMessage   string   `json:"banner_message"`
	SSLExpiresAt    string   `json:"ssl_expires_at,omitempty"`
	EnabledFeatures []string `json:"enabled_features"`
	ActiveFeatures  []string `json:"active_features"`
	PausedFeatures  []string `json:"paused_features"`
	CheckedAt       string   `json:"checked_at"`
	Signature       string   `json:"signature"`
}

// GetSignedLicenseStatus returns a signed retainer status payload for graceful soft feature-gating.
// The client's public_website always remains active while managed add-ons pause gracefully when unpaid.
func (s *AppService) GetSignedLicenseStatus(ctx context.Context, platformID string) (*LicenseStatusPayload, error) {
	if _, err := uuid.Parse(platformID); err != nil {
		return nil, domain.NewValidationError("invalid platform_id", nil)
	}
	plat, err := s.store.GetManagedPlatformByID(ctx, platformID)
	if err != nil {
		return nil, err
	}
	sub, _ := s.store.GetSubscriptionByPlatformID(ctx, platformID)

	status := "active"
	banner := "Your 0906 Technologies care plan is active."
	features := []string{"email_marketing", "client_portal", "automated_forms", "live_chat"}
	if sub != nil {
		status = string(sub.Status)
		var parsed []string
		if err := json.Unmarshal(sub.EnabledFeatures, &parsed); err == nil && len(parsed) > 0 {
			features = parsed
		}
		switch sub.Status {
		case domain.SubPastDue:
			banner = "Payment overdue. Please settle your care plan to avoid pausing managed add-ons."
		case domain.SubGracePeriod:
			banner = "Grace period active. Your public website remains live, while managed add-ons will pause soon unless renewed."
		case domain.SubPaused:
			banner = "Managed add-ons are paused pending renewal. Your public website remains online — renew anytime to unlock instantly."
		case domain.SubCanceled:
			banner = "Subscription ended. Your public website remains online; contact 0906 Technologies to restore managed add-ons."
		}
	}

	activeFeatures := []string{"public_website"}
	pausedFeatures := []string{}
	if status == string(domain.SubPaused) || status == string(domain.SubCanceled) {
		pausedFeatures = append(pausedFeatures, features...)
	} else {
		activeFeatures = append(activeFeatures, features...)
	}

	sslExp := ""
	if plat.SSLExpiresAt != nil {
		sslExp = plat.SSLExpiresAt.UTC().Format(time.RFC3339)
	}
	checkedAt := time.Now().UTC().Format(time.RFC3339)
	sigInput := fmt.Sprintf("%s|%s|%s|%s", platformID, status, strings.Join(activeFeatures, ","), checkedAt)
	secret := strings.TrimSpace(s.cfg.Webhooks.MonitorSecret)
	if secret == "" {
		secret = s.cfg.Security.JWTSecret
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(sigInput))

	return &LicenseStatusPayload{
		PlatformID:      platformID,
		Status:          status,
		BannerMessage:   banner,
		SSLExpiresAt:    sslExp,
		EnabledFeatures: features,
		ActiveFeatures:  activeFeatures,
		PausedFeatures:  pausedFeatures,
		CheckedAt:       checkedAt,
		Signature:       hex.EncodeToString(mac.Sum(nil)),
	}, nil
}

// ListIncidentTickets returns incident tickets filtered optionally by platform and status.
func (s *AppService) ListIncidentTickets(ctx context.Context, platformID, status string) ([]domain.IncidentTicket, error) {
	return s.store.ListIncidentTickets(ctx, platformID, status)
}

// CreateWorkLogInput defines the payload for recording a manual engineering work log.
type CreateWorkLogInput struct {
	PlatformID      string  `json:"platform_id"`
	Category        string  `json:"category"`
	Title           string  `json:"title"`
	ImpactSummary   string  `json:"impact_summary"`
	HoursSpent      float64 `json:"hours_spent"`
	IsClientVisible bool    `json:"is_client_visible"`
}

// CreateWorkLog records a manual behind-the-scenes engineering work log entry.
func (s *AppService) CreateWorkLog(ctx context.Context, in CreateWorkLogInput, performedBy string) (*domain.EngineeringWorkLog, error) {
	if _, err := uuid.Parse(in.PlatformID); err != nil {
		return nil, domain.NewValidationError("invalid platform_id", nil)
	}
	if strings.TrimSpace(in.Title) == "" || strings.TrimSpace(in.ImpactSummary) == "" {
		return nil, domain.NewValidationError("title and impact_summary are required", nil)
	}
	cat := strings.ToLower(strings.TrimSpace(in.Category))
	if cat == "" {
		cat = "maintenance"
	}
	w := &domain.EngineeringWorkLog{
		PlatformID:      in.PlatformID,
		Source:          "manual",
		Category:        cat,
		Title:           strings.TrimSpace(in.Title),
		ImpactSummary:   strings.TrimSpace(in.ImpactSummary),
		HoursSpent:      in.HoursSpent,
		PerformedBy:     performedBy,
		IsClientVisible: in.IsClientVisible,
	}
	if err := s.store.CreateWorkLog(ctx, w); err != nil {
		return nil, err
	}
	return w, nil
}

// GetClientPortalStatus returns plain-English platform health, resource consumption,
// engineering care updates, and reports for a tokenized Client Transparency Portal.
func (s *AppService) GetClientPortalStatus(ctx context.Context, portalToken string) (*domain.ClientPortalStatus, error) {
	token := strings.TrimSpace(portalToken)
	if len(token) < 16 {
		return nil, domain.NewNotFoundError("client transparency portal not found")
	}
	platform, err := s.store.GetManagedPlatformByPortalTokenHash(ctx, security.HashToken(token))
	if err != nil {
		return nil, err
	}

	end := time.Now().UTC()
	start := end.AddDate(0, 0, -30)
	sum, err := s.store.BuildPlainEnglishReportSummary(ctx, platform.ID, start, end)
	if err != nil {
		return nil, err
	}
	sub, _ := s.store.GetSubscriptionByPlatformID(ctx, platform.ID)
	incidents, _ := s.store.ListIncidentTickets(ctx, platform.ID, "")
	workLogs, _ := s.store.ListWorkLogsByPlatform(ctx, platform.ID, true, 10)
	clientReports, _ := s.store.ListClientReportsByPlatform(ctx, platform.ID, 6)

	statusSummary := "All systems are running smoothly."
	switch platform.Status {
	case domain.PlatformDegraded:
		statusSummary = "Performance is slightly slower than normal; our team is monitoring closely."
	case domain.PlatformDown:
		statusSummary = "Temporary service interruption detected; our engineering team is actively restoring service."
	case domain.PlatformMaintenance:
		statusSummary = "Scheduled maintenance is currently underway."
	}

	return &domain.ClientPortalStatus{
		ClientName:         platform.ClientName,
		PlatformURL:        platform.BaseURL,
		Status:             platform.Status,
		StatusSummary:      statusSummary,
		Availability30Day:  sum.AvailabilityPct,
		Summary30Day:       *sum,
		ActiveSubscription: sub,
		RecentIncidents:    incidents,
		RecentCareUpdates:  workLogs,
		RecentReports:      clientReports,
	}, nil
}

// GenerateClientReport builds a plain-English business & resource-value report, saves a branded PDF to S3,
// and optionally emails the executive summary to the client.
func (s *AppService) GenerateClientReport(ctx context.Context, platformID, clientEmail string, start, end time.Time, sendEmail bool) (*domain.ClientReport, error) {
	if _, err := uuid.Parse(platformID); err != nil {
		return nil, domain.NewValidationError("invalid platform_id", nil)
	}
	platform, err := s.store.GetManagedPlatformByID(ctx, platformID)
	if err != nil {
		return nil, err
	}

	sum, err := s.store.BuildPlainEnglishReportSummary(ctx, platform.ID, start, end)
	if err != nil {
		return nil, err
	}

	pdfBytes := reports.GenerateClientReportPDF(platform.ClientName, platform.BaseURL, *sum)
	s3Key := fmt.Sprintf("reports/%s/%s_%s.pdf", platform.ID, start.Format("2006-01-02"), end.Format("2006-01-02"))
	if s.s3 != nil {
		if err := s.s3.PutObjectBytes(ctx, s3Key, "application/pdf", pdfBytes); err != nil {
			return nil, err
		}
	}

	targetEmail := strings.ToLower(strings.TrimSpace(clientEmail))
	if targetEmail == "" {
		if sub, _ := s.store.GetSubscriptionByPlatformID(ctx, platform.ID); sub != nil {
			targetEmail = sub.ClientEmail
		}
	}

	var sentAt *time.Time
	if sendEmail && targetEmail != "" {
		body := fmt.Sprintf(
			"Your %s accountability report is ready. Platform uptime: %.2f%% | Database used: %.1f MB | Data transferred: %.2f GB | Engineering care delivered: %.1f hours.",
			sum.PeriodLabel, sum.AvailabilityPct, sum.DatabaseStorageMB, sum.DataConsumedGB, sum.EngineeringCareHours,
		)
		if err := s.sendTransactionalEmail(
			ctx,
			targetEmail,
			fmt.Sprintf("%s — Monthly Accountability & Value Report", platform.ClientName),
			renderBrandedEmail("Executive Value & Usage Report", "Hello "+platform.ClientName+",", body, ""),
		); err == nil {
			now := time.Now().UTC()
			sentAt = &now
		}
	}

	rep := &domain.ClientReport{
		ClientName:  platform.ClientName,
		ClientEmail: targetEmail,
		PlatformID:  platform.ID,
		PeriodStart: start,
		PeriodEnd:   end,
		Summary:     *sum,
		PDFS3Key:    s3Key,
		SentAt:      sentAt,
	}
	if err := s.store.CreateClientReport(ctx, rep); err != nil {
		return nil, err
	}
	return rep, nil
}

// GetClientReportDownloadURL generates a short-lived presigned S3 GET URL for a client report PDF.
func (s *AppService) GetClientReportDownloadURL(ctx context.Context, reportID string) (string, error) {
	if s.s3 == nil {
		return "", &domain.AppError{
			Err:     domain.ErrServiceUnavailable,
			Code:    "STORAGE_UNAVAILABLE",
			Message: "object storage is not configured",
		}
	}
	rep, err := s.store.GetClientReportByID(ctx, reportID)
	if err != nil {
		return "", err
	}
	return s.s3.PresignGet(ctx, rep.PDFS3Key, fmt.Sprintf("0906-report-%s.pdf", rep.PeriodEnd.Format("2006-01")))
}

// HandlePaystackWebhook processes Paystack charge.success and invoice.payment_failed events.
func (s *AppService) HandlePaystackWebhook(ctx context.Context, rawBody []byte) error {
	var ev struct {
		Event string `json:"event"`
		Data  struct {
			Reference        string `json:"reference"`
			Amount           int64  `json:"amount"`
			Currency         string `json:"currency"`
			SubscriptionCode string `json:"subscription_code"`
			Customer         struct {
				Email string `json:"email"`
			} `json:"customer"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rawBody, &ev); err != nil {
		return domain.NewValidationError("malformed paystack payload", nil)
	}
	subID := ev.Data.SubscriptionCode
	if subID == "" {
		return nil
	}
	paid := ev.Event == "charge.success" || ev.Event == "subscription.create"
	failed := ev.Event == "invoice.payment_failed"
	if !paid && !failed {
		return nil
	}
	if s.redis != nil && ev.Data.Reference != "" {
		if claimed, err := s.redis.ClaimIdempotencyKey(ctx, "paystack", ev.Event+":"+ev.Data.Reference, 24*time.Hour); err == nil && !claimed {
			return nil
		}
	}
	currency := strings.ToUpper(ev.Data.Currency)
	if currency == "" {
		currency = "NGN"
	}
	return s.store.RecordGatewayPaymentSync(
		ctx, subID, paid, "PSK-"+ev.Data.Reference, ev.Data.Customer.Email,
		"Paystack Subscription Renewal", currency, ev.Data.Amount,
	)
}

// HandleStripeWebhook processes Stripe invoice.paid and invoice.payment_failed events.
func (s *AppService) HandleStripeWebhook(ctx context.Context, rawBody []byte) error {
	var ev struct {
		Type string `json:"type"`
		Data struct {
			Object struct {
				ID            string `json:"id"`
				Subscription  string `json:"subscription"`
				AmountPaid    int64  `json:"amount_paid"`
				Currency      string `json:"currency"`
				CustomerEmail string `json:"customer_email"`
			} `json:"object"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rawBody, &ev); err != nil {
		return domain.NewValidationError("malformed stripe payload", nil)
	}
	subID := ev.Data.Object.Subscription
	if subID == "" {
		return nil
	}
	paid := ev.Type == "invoice.paid"
	failed := ev.Type == "invoice.payment_failed"
	if !paid && !failed {
		return nil
	}
	if s.redis != nil && ev.Data.Object.ID != "" {
		if claimed, err := s.redis.ClaimIdempotencyKey(ctx, "stripe", ev.Type+":"+ev.Data.Object.ID, 24*time.Hour); err == nil && !claimed {
			return nil
		}
	}
	currency := strings.ToUpper(ev.Data.Object.Currency)
	if currency == "" {
		currency = "USD"
	}
	return s.store.RecordGatewayPaymentSync(
		ctx, subID, paid, "STR-"+ev.Data.Object.ID, ev.Data.Object.CustomerEmail,
		"Stripe Subscription Renewal", currency, ev.Data.Object.AmountPaid,
	)
}
