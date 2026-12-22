package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/jackc/pgx/v5"
)

// CreateManagedPlatform inserts a new managed client platform.
func (s *Store) CreateManagedPlatform(ctx context.Context, p *domain.ManagedPlatform) error {
	emails := p.AlertEmails
	if len(emails) == 0 {
		emails = json.RawMessage(`[]`)
	}
	const q = `
		INSERT INTO managed_platforms (
			client_name, project_id, base_url, health_path, probe_interval_sec,
			telemetry_secret_hash, portal_token_hash, alert_emails, status
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, last_uptime_pct, created_at, updated_at`
	return s.pool.QueryRow(ctx, q,
		p.ClientName, p.ProjectID, p.BaseURL, p.HealthPath, p.ProbeIntervalSec,
		p.TelemetrySecretHash, p.PortalTokenHash, emails, string(p.Status),
	).Scan(&p.ID, &p.LastUptimePct, &p.CreatedAt, &p.UpdatedAt)
}

// ListManagedPlatforms returns all managed client platforms.
func (s *Store) ListManagedPlatforms(ctx context.Context) ([]domain.ManagedPlatform, error) {
	const q = `
		SELECT id, client_name, project_id, base_url, health_path, probe_interval_sec,
		       alert_emails, status, last_checked_at, last_uptime_pct, ssl_expires_at, created_at, updated_at
		FROM managed_platforms
		ORDER BY created_at DESC`
	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list managed platforms: %w", err)
	}
	defer rows.Close()

	out := make([]domain.ManagedPlatform, 0)
	for rows.Next() {
		var p domain.ManagedPlatform
		var status string
		if err := rows.Scan(
			&p.ID, &p.ClientName, &p.ProjectID, &p.BaseURL, &p.HealthPath, &p.ProbeIntervalSec,
			&p.AlertEmails, &status, &p.LastCheckedAt, &p.LastUptimePct, &p.SSLExpiresAt,
			&p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan managed platform: %w", err)
		}
		p.Status = domain.PlatformStatus(status)
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetManagedPlatformByID fetches a managed platform by ID.
func (s *Store) GetManagedPlatformByID(ctx context.Context, id string) (*domain.ManagedPlatform, error) {
	const q = `
		SELECT id, client_name, project_id, base_url, health_path, probe_interval_sec,
		       alert_emails, status, last_checked_at, last_uptime_pct, ssl_expires_at, created_at, updated_at
		FROM managed_platforms
		WHERE id = $1`
	var p domain.ManagedPlatform
	var status string
	err := s.pool.QueryRow(ctx, q, id).Scan(
		&p.ID, &p.ClientName, &p.ProjectID, &p.BaseURL, &p.HealthPath, &p.ProbeIntervalSec,
		&p.AlertEmails, &status, &p.LastCheckedAt, &p.LastUptimePct, &p.SSLExpiresAt,
		&p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("managed platform not found")
		}
		return nil, fmt.Errorf("get managed platform: %w", err)
	}
	p.Status = domain.PlatformStatus(status)
	return &p, nil
}

// GetManagedPlatformByPortalTokenHash fetches a managed platform by its hashed portal token.
func (s *Store) GetManagedPlatformByPortalTokenHash(ctx context.Context, tokenHash string) (*domain.ManagedPlatform, error) {
	const q = `
		SELECT id, client_name, project_id, base_url, health_path, probe_interval_sec,
		       alert_emails, status, last_checked_at, last_uptime_pct, ssl_expires_at, created_at, updated_at
		FROM managed_platforms
		WHERE portal_token_hash = $1`
	var p domain.ManagedPlatform
	var status string
	err := s.pool.QueryRow(ctx, q, tokenHash).Scan(
		&p.ID, &p.ClientName, &p.ProjectID, &p.BaseURL, &p.HealthPath, &p.ProbeIntervalSec,
		&p.AlertEmails, &status, &p.LastCheckedAt, &p.LastUptimePct, &p.SSLExpiresAt,
		&p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("client transparency portal not found")
		}
		return nil, fmt.Errorf("get platform by portal token: %w", err)
	}
	p.Status = domain.PlatformStatus(status)
	return &p, nil
}

// CreateSubscriptionPlan inserts a new subscription plan.
func (s *Store) CreateSubscriptionPlan(ctx context.Context, plan *domain.SubscriptionPlan) error {
	features := plan.Features
	if len(features) == 0 {
		features = json.RawMessage(`[]`)
	}
	const q = `
		INSERT INTO subscription_plans (slug, name, currency, amount_cents, billing_interval, features, is_active)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, created_at, updated_at`
	err := s.pool.QueryRow(ctx, q,
		plan.Slug, plan.Name, plan.Currency, plan.AmountCents, plan.BillingInterval, features, plan.IsActive,
	).Scan(&plan.ID, &plan.CreatedAt, &plan.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return domain.NewConflictError("subscription plan slug already exists")
		}
		return fmt.Errorf("insert subscription plan: %w", err)
	}
	return nil
}

// ListSubscriptionPlans returns all subscription plans ordered by price.
func (s *Store) ListSubscriptionPlans(ctx context.Context) ([]domain.SubscriptionPlan, error) {
	const q = `
		SELECT id, slug, name, currency, amount_cents, billing_interval, features, is_active, created_at, updated_at
		FROM subscription_plans
		ORDER BY amount_cents ASC`
	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list subscription plans: %w", err)
	}
	defer rows.Close()

	out := make([]domain.SubscriptionPlan, 0)
	for rows.Next() {
		var p domain.SubscriptionPlan
		if err := rows.Scan(&p.ID, &p.Slug, &p.Name, &p.Currency, &p.AmountCents, &p.BillingInterval, &p.Features, &p.IsActive, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan subscription plan: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// CreateClientSubscription inserts a new client subscription.
func (s *Store) CreateClientSubscription(ctx context.Context, sub *domain.ClientSubscription) error {
	features := sub.EnabledFeatures
	if len(features) == 0 {
		features = json.RawMessage(`[]`)
	}
	const q = `
		INSERT INTO client_subscriptions (
			client_name, client_email, plan_id, platform_id, gateway, external_subscription_id,
			status, enabled_features, current_period_start, current_period_end
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id, created_at, updated_at`
	return s.pool.QueryRow(ctx, q,
		sub.ClientName, sub.ClientEmail, sub.PlanID, sub.PlatformID, sub.Gateway, sub.ExternalSubscriptionID,
		string(sub.Status), features, sub.CurrentPeriodStart, sub.CurrentPeriodEnd,
	).Scan(&sub.ID, &sub.CreatedAt, &sub.UpdatedAt)
}

// ListClientSubscriptions returns all client subscriptions.
func (s *Store) ListClientSubscriptions(ctx context.Context) ([]domain.ClientSubscription, error) {
	const q = `
		SELECT id, client_name, client_email, plan_id, platform_id, gateway, external_subscription_id,
		       status, dunning_step, dunning_next_at, enabled_features, current_period_start, current_period_end, created_at, updated_at
		FROM client_subscriptions
		ORDER BY created_at DESC`
	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list client subscriptions: %w", err)
	}
	defer rows.Close()

	out := make([]domain.ClientSubscription, 0)
	for rows.Next() {
		var sub domain.ClientSubscription
		var status string
		if err := rows.Scan(
			&sub.ID, &sub.ClientName, &sub.ClientEmail, &sub.PlanID, &sub.PlatformID,
			&sub.Gateway, &sub.ExternalSubscriptionID, &status, &sub.DunningStep, &sub.DunningNextAt,
			&sub.EnabledFeatures, &sub.CurrentPeriodStart, &sub.CurrentPeriodEnd, &sub.CreatedAt, &sub.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan client subscription: %w", err)
		}
		sub.Status = domain.SubscriptionStatus(status)
		out = append(out, sub)
	}
	return out, rows.Err()
}

// GetSubscriptionByPlatformID returns the latest subscription for a managed platform.
func (s *Store) GetSubscriptionByPlatformID(ctx context.Context, platformID string) (*domain.ClientSubscription, error) {
	const q = `
		SELECT id, client_name, client_email, plan_id, platform_id, gateway, external_subscription_id,
		       status, dunning_step, dunning_next_at, enabled_features, current_period_start, current_period_end, created_at, updated_at
		FROM client_subscriptions
		WHERE platform_id = $1
		ORDER BY created_at DESC
		LIMIT 1`
	var sub domain.ClientSubscription
	var status string
	err := s.pool.QueryRow(ctx, q, platformID).Scan(
		&sub.ID, &sub.ClientName, &sub.ClientEmail, &sub.PlanID, &sub.PlatformID,
		&sub.Gateway, &sub.ExternalSubscriptionID, &status, &sub.DunningStep, &sub.DunningNextAt,
		&sub.EnabledFeatures, &sub.CurrentPeriodStart, &sub.CurrentPeriodEnd, &sub.CreatedAt, &sub.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("get subscription by platform: %w", err)
	}
	sub.Status = domain.SubscriptionStatus(status)
	return &sub, nil
}

// RecordGatewayPaymentSync updates a subscription on payment success or failure and records an invoice if paid.
func (s *Store) RecordGatewayPaymentSync(
	ctx context.Context,
	externalSubID string,
	paid bool,
	invoiceNumber, clientName, description, currency string,
	amountCents int64,
) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if paid {
		const updateSub = `
			UPDATE client_subscriptions
			SET status = 'active', dunning_step = 0, dunning_next_at = NULL,
			    current_period_start = NOW(), current_period_end = NOW() + INTERVAL '30 days'
			WHERE external_subscription_id = $1`
		_, _ = tx.Exec(ctx, updateSub, externalSubID)

		const insertInvoice = `
			INSERT INTO financial_records (invoice_number, client_name, description, currency, amount_cents, status, due_date, paid_at)
			VALUES ($1, $2, $3, $4, $5, 'paid', CURRENT_DATE, NOW())
			ON CONFLICT (invoice_number) DO NOTHING`
		if _, err := tx.Exec(ctx, insertInvoice, invoiceNumber, clientName, description, currency, amountCents); err != nil {
			return fmt.Errorf("insert synced invoice: %w", err)
		}
	} else {
		const markPastDue = `
			UPDATE client_subscriptions
			SET status = 'grace_period', dunning_step = 1, dunning_next_at = NOW()
			WHERE external_subscription_id = $1`
		_, _ = tx.Exec(ctx, markPastDue, externalSubID)
	}

	return tx.Commit(ctx)
}

// ListSubscriptionsDueForDunning returns subscriptions needing their next automated dunning reminder.
func (s *Store) ListSubscriptionsDueForDunning(ctx context.Context, limit int) ([]domain.ClientSubscription, error) {
	if limit <= 0 {
		limit = 20
	}
	const q = `
		SELECT id, client_name, client_email, plan_id, platform_id, gateway, external_subscription_id,
		       status, dunning_step, dunning_next_at, enabled_features, current_period_start, current_period_end, created_at, updated_at
		FROM client_subscriptions
		WHERE status IN ('past_due', 'grace_period') AND dunning_next_at IS NOT NULL AND dunning_next_at <= NOW()
		ORDER BY dunning_next_at ASC
		LIMIT $1`
	rows, err := s.pool.Query(ctx, q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]domain.ClientSubscription, 0)
	for rows.Next() {
		var sub domain.ClientSubscription
		var status string
		if err := rows.Scan(
			&sub.ID, &sub.ClientName, &sub.ClientEmail, &sub.PlanID, &sub.PlatformID,
			&sub.Gateway, &sub.ExternalSubscriptionID, &status, &sub.DunningStep, &sub.DunningNextAt,
			&sub.EnabledFeatures, &sub.CurrentPeriodStart, &sub.CurrentPeriodEnd, &sub.CreatedAt, &sub.UpdatedAt,
		); err != nil {
			return nil, err
		}
		sub.Status = domain.SubscriptionStatus(status)
		out = append(out, sub)
	}
	return out, rows.Err()
}

// AdvanceSubscriptionDunning updates a subscription's dunning step, status, and next reminder timestamp.
func (s *Store) AdvanceSubscriptionDunning(ctx context.Context, subID string, nextStep int, nextStatus domain.SubscriptionStatus, nextAt *time.Time) error {
	const q = `UPDATE client_subscriptions SET dunning_step = $2, status = $3, dunning_next_at = $4 WHERE id = $1`
	_, err := s.pool.Exec(ctx, q, subID, nextStep, string(nextStatus), nextAt)
	return err
}

// UpdateSubscriptionStatus updates a client subscription's status.
func (s *Store) UpdateSubscriptionStatus(ctx context.Context, subID string, nextStatus domain.SubscriptionStatus) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE client_subscriptions
		SET status = $2,
		    dunning_step = CASE WHEN $2 IN ('active', 'trialing') THEN 0 ELSE dunning_step END,
		    dunning_next_at = CASE WHEN $2 IN ('active', 'trialing', 'paused', 'canceled') THEN NULL ELSE dunning_next_at END
		WHERE id = $1`, subID, string(nextStatus))
	if err != nil {
		return fmt.Errorf("update subscription status: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.NewNotFoundError("subscription not found")
	}
	return nil
}

// CreateIncidentWithOutbox atomically marks the platform down, creates an incident ticket,
// and enqueues a platform.down outbox event so the client outage email is never lost.
func (s *Store) CreateIncidentWithOutbox(ctx context.Context, ticket *domain.IncidentTicket, alertEmails json.RawMessage, clientName, baseURL string) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Prevent duplicate open P1 tickets for the same platform
	var existingID string
	_ = tx.QueryRow(ctx, `SELECT id FROM incident_tickets WHERE platform_id = $1 AND status != 'resolved' LIMIT 1`, ticket.PlatformID).Scan(&existingID)
	if existingID != "" {
		ticket.ID = existingID
		return tx.Commit(ctx)
	}

	if _, err := tx.Exec(ctx, `UPDATE managed_platforms SET status = 'down', last_checked_at = NOW() WHERE id = $1`, ticket.PlatformID); err != nil {
		return fmt.Errorf("mark platform down: %w", err)
	}

	const insertTicket = `
		INSERT INTO incident_tickets (ticket_number, platform_id, severity, status, title, reason, client_notified_at)
		VALUES ($1, $2, $3, 'open', $4, $5, NOW())
		RETURNING id, detected_at, created_at, updated_at`
	if err := tx.QueryRow(ctx, insertTicket,
		ticket.TicketNumber, ticket.PlatformID, string(ticket.Severity), ticket.Title, ticket.Reason,
	).Scan(&ticket.ID, &ticket.DetectedAt, &ticket.CreatedAt, &ticket.UpdatedAt); err != nil {
		return fmt.Errorf("insert incident ticket: %w", err)
	}

	payload, _ := json.Marshal(map[string]any{
		"ticket":       ticket,
		"client_name":  clientName,
		"base_url":     baseURL,
		"alert_emails": json.RawMessage(alertEmails),
	})
	if _, err := tx.Exec(ctx,
		`INSERT INTO outbox_events (aggregate_type, aggregate_id, event_type, payload) VALUES ('incident', $1, 'platform.down', $2)`,
		ticket.ID, payload,
	); err != nil {
		return fmt.Errorf("insert platform.down outbox: %w", err)
	}

	return tx.Commit(ctx)
}

// ResolveOpenIncidentsWithOutbox resolves open incidents for a platform, logs the fix in engineering_work_logs,
// and enqueues a platform.recovered outbox event for automatic client restoration notification.
func (s *Store) ResolveOpenIncidentsWithOutbox(ctx context.Context, platformID, clientName, baseURL string, alertEmails json.RawMessage) (int, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `UPDATE managed_platforms SET status = 'healthy', last_checked_at = NOW() WHERE id = $1`, platformID); err != nil {
		return 0, fmt.Errorf("mark platform healthy: %w", err)
	}

	const resolveQ = `
		UPDATE incident_tickets
		SET status = 'resolved', resolved_at = NOW()
		WHERE platform_id = $1 AND status != 'resolved'
		RETURNING id, ticket_number, title, reason, detected_at, resolved_at`
	rows, err := tx.Query(ctx, resolveQ, platformID)
	if err != nil {
		return 0, fmt.Errorf("resolve open incidents: %w", err)
	}

	type resolvedInfo struct {
		ID           string
		TicketNumber string
		Title        string
		Reason       string
		DetectedAt   time.Time
		ResolvedAt   time.Time
	}
	var resolved []resolvedInfo
	for rows.Next() {
		var r resolvedInfo
		if err := rows.Scan(&r.ID, &r.TicketNumber, &r.Title, &r.Reason, &r.DetectedAt, &r.ResolvedAt); err != nil {
			rows.Close()
			return 0, err
		}
		resolved = append(resolved, r)
	}
	rows.Close()

	for _, r := range resolved {
		// Automatically record behind-the-scenes engineering care
		_, _ = tx.Exec(ctx, `
			INSERT INTO engineering_work_logs (platform_id, incident_id, source, category, title, impact_summary, hours_spent, performed_by, is_client_visible)
			VALUES ($1, $2, 'incident_fix', 'infrastructure', $3, $4, 0.50, '0906 Reliability Team', TRUE)`,
			platformID, r.ID,
			"Restored service: "+r.Title,
			fmt.Sprintf("Automated monitoring detected and our engineering team resolved an interruption (%s). Service is back online.", r.Reason),
		)

		payload, _ := json.Marshal(map[string]any{
			"ticket_id":     r.ID,
			"ticket_number": r.TicketNumber,
			"title":         r.Title,
			"client_name":   clientName,
			"base_url":      baseURL,
			"alert_emails":  json.RawMessage(alertEmails),
			"duration_mins": int(r.ResolvedAt.Sub(r.DetectedAt).Minutes()),
		})
		if _, err := tx.Exec(ctx,
			`INSERT INTO outbox_events (aggregate_type, aggregate_id, event_type, payload) VALUES ('incident', $1, 'platform.recovered', $2)`,
			r.ID, payload,
		); err != nil {
			return 0, fmt.Errorf("insert platform.recovered outbox: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return len(resolved), nil
}

// ListIncidentTickets returns incident tickets filtered optionally by platform and status.
func (s *Store) ListIncidentTickets(ctx context.Context, platformID, status string) ([]domain.IncidentTicket, error) {
	const q = `
		SELECT id, ticket_number, platform_id, severity, status, title, reason, detected_at, resolved_at, client_notified_at, created_at, updated_at
		FROM incident_tickets
		WHERE ($1 = '' OR platform_id::text = $1)
		  AND ($2 = '' OR status = $2)
		ORDER BY detected_at DESC
		LIMIT 100`
	rows, err := s.pool.Query(ctx, q, platformID, status)
	if err != nil {
		return nil, fmt.Errorf("list incident tickets: %w", err)
	}
	defer rows.Close()

	out := make([]domain.IncidentTicket, 0)
	for rows.Next() {
		var t domain.IncidentTicket
		var sev, st string
		if err := rows.Scan(&t.ID, &t.TicketNumber, &t.PlatformID, &sev, &st, &t.Title, &t.Reason, &t.DetectedAt, &t.ResolvedAt, &t.ClientNotifiedAt, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		t.Severity = domain.IncidentSeverity(sev)
		t.Status = domain.IncidentStatus(st)
		out = append(out, t)
	}
	return out, rows.Err()
}

// CreateWorkLog inserts a behind-the-scenes engineering work log entry.
func (s *Store) CreateWorkLog(ctx context.Context, w *domain.EngineeringWorkLog) error {
	const q = `
		INSERT INTO engineering_work_logs (
			platform_id, incident_id, source, category, title, impact_summary,
			hours_spent, commit_sha, performed_by, is_client_visible
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id, created_at`
	return s.pool.QueryRow(ctx, q,
		w.PlatformID, w.IncidentID, w.Source, w.Category, w.Title, w.ImpactSummary,
		w.HoursSpent, w.CommitSHA, w.PerformedBy, w.IsClientVisible,
	).Scan(&w.ID, &w.CreatedAt)
}

// ListWorkLogsByPlatform returns engineering work logs for a platform.
func (s *Store) ListWorkLogsByPlatform(ctx context.Context, platformID string, clientOnly bool, limit int) ([]domain.EngineeringWorkLog, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	const q = `
		SELECT id, platform_id, incident_id, source, category, title, impact_summary,
		       hours_spent, performed_by, is_client_visible, created_at
		FROM engineering_work_logs
		WHERE platform_id = $1 AND ($2 = FALSE OR is_client_visible = TRUE)
		ORDER BY created_at DESC
		LIMIT $3`
	rows, err := s.pool.Query(ctx, q, platformID, clientOnly, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]domain.EngineeringWorkLog, 0)
	for rows.Next() {
		var w domain.EngineeringWorkLog
		if err := rows.Scan(
			&w.ID, &w.PlatformID, &w.IncidentID, &w.Source, &w.Category, &w.Title,
			&w.ImpactSummary, &w.HoursSpent, &w.PerformedBy, &w.IsClientVisible, &w.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// UpsertPlatformDailyMetrics records or accumulates daily platform uptime and resource metrics.
func (s *Store) UpsertPlatformDailyMetrics(ctx context.Context, m *domain.PlatformMetricsDaily) error {
	const q = `
		INSERT INTO platform_metrics_daily (
			platform_id, metric_date, uptime_pct, avg_latency_ms, p95_latency_ms,
			checks_total, checks_failed, db_storage_mb, media_storage_mb,
			bandwidth_gb, requests_served, backups_completed, emails_sent, tickets_resolved, engineering_hours
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
		ON CONFLICT (platform_id, metric_date) DO UPDATE SET
			uptime_pct = EXCLUDED.uptime_pct,
			avg_latency_ms = EXCLUDED.avg_latency_ms,
			p95_latency_ms = EXCLUDED.p95_latency_ms,
			checks_total = platform_metrics_daily.checks_total + EXCLUDED.checks_total,
			checks_failed = platform_metrics_daily.checks_failed + EXCLUDED.checks_failed,
			db_storage_mb = GREATEST(platform_metrics_daily.db_storage_mb, EXCLUDED.db_storage_mb),
			media_storage_mb = GREATEST(platform_metrics_daily.media_storage_mb, EXCLUDED.media_storage_mb),
			bandwidth_gb = platform_metrics_daily.bandwidth_gb + EXCLUDED.bandwidth_gb,
			requests_served = platform_metrics_daily.requests_served + EXCLUDED.requests_served,
			backups_completed = platform_metrics_daily.backups_completed + EXCLUDED.backups_completed,
			emails_sent = platform_metrics_daily.emails_sent + EXCLUDED.emails_sent,
			tickets_resolved = platform_metrics_daily.tickets_resolved + EXCLUDED.tickets_resolved,
			engineering_hours = platform_metrics_daily.engineering_hours + EXCLUDED.engineering_hours`
	_, err := s.pool.Exec(ctx, q,
		m.PlatformID, m.MetricDate, m.UptimePct, m.AvgLatencyMs, m.P95LatencyMs,
		m.ChecksTotal, m.ChecksFailed, m.DBStorageMB, m.MediaStorageMB,
		m.BandwidthGB, m.RequestsServed, m.BackupsCompleted, m.EmailsSent, m.TicketsResolved, m.EngineeringHours,
	)
	return err
}

// BuildPlainEnglishReportSummary aggregates business-friendly metrics over [start, end].
func (s *Store) BuildPlainEnglishReportSummary(ctx context.Context, platformID string, start, end time.Time) (*domain.ClientReportSummary, error) {
	const q = `
		SELECT
			COALESCE(AVG(uptime_pct), 100.00),
			COALESCE(MAX(db_storage_mb), 0),
			COALESCE(MAX(media_storage_mb), 0),
			COALESCE(SUM(bandwidth_gb), 0),
			COALESCE(SUM(requests_served), 0),
			COALESCE(SUM(backups_completed), 0),
			COALESCE(SUM(emails_sent), 0),
			COALESCE(SUM(tickets_resolved), 0)
		FROM platform_metrics_daily
		WHERE platform_id = $1 AND metric_date BETWEEN $2::date AND $3::date`

	sum := &domain.ClientReportSummary{
		PeriodLabel: fmt.Sprintf("%s to %s", start.Format("Jan 02, 2006"), end.Format("Jan 02, 2006")),
	}
	if err := s.pool.QueryRow(ctx, q, platformID, start, end).Scan(
		&sum.AvailabilityPct, &sum.DatabaseStorageMB, &sum.MediaStorageMB,
		&sum.DataConsumedGB, &sum.CustomerRequests, &sum.BackupsCompleted,
		&sum.EmailsDelivered, &sum.IncidentsResolved,
	); err != nil {
		return nil, fmt.Errorf("aggregate platform metrics: %w", err)
	}

	const hoursQ = `
		SELECT COALESCE(SUM(hours_spent), 0)
		FROM engineering_work_logs
		WHERE platform_id = $1 AND is_client_visible = TRUE AND created_at::date BETWEEN $2::date AND $3::date`
	_ = s.pool.QueryRow(ctx, hoursQ, platformID, start, end).Scan(&sum.EngineeringCareHours)

	logs, _ := s.ListWorkLogsByPlatform(ctx, platformID, true, 5)
	sum.KeyImprovements = make([]string, 0, len(logs))
	for _, l := range logs {
		sum.KeyImprovements = append(sum.KeyImprovements, fmt.Sprintf("%s — %s", l.Title, l.ImpactSummary))
	}

	switch {
	case sum.AvailabilityPct >= 99.9:
		sum.ServiceStatusLabel = "Excellent — Your platform stayed online reliably"
	case sum.AvailabilityPct >= 99.0:
		sum.ServiceStatusLabel = "Good — Minor interruptions resolved quickly"
	default:
		sum.ServiceStatusLabel = "Attention — Reliability improvements underway"
	}

	return sum, nil
}

// CreateClientReport persists a generated client accountability report.
func (s *Store) CreateClientReport(ctx context.Context, r *domain.ClientReport) error {
	sumBytes, err := json.Marshal(r.Summary)
	if err != nil {
		return err
	}
	const q = `
		INSERT INTO client_reports (client_name, client_email, platform_id, period_start, period_end, summary, pdf_s3_key, sent_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, created_at`
	return s.pool.QueryRow(ctx, q,
		r.ClientName, r.ClientEmail, r.PlatformID, r.PeriodStart, r.PeriodEnd, sumBytes, r.PDFS3Key, r.SentAt,
	).Scan(&r.ID, &r.CreatedAt)
}

// GetClientReportByID fetches a client accountability report by ID.
func (s *Store) GetClientReportByID(ctx context.Context, id string) (*domain.ClientReport, error) {
	const q = `
		SELECT id, client_name, client_email, platform_id, period_start, period_end, summary, pdf_s3_key, sent_at, created_at
		FROM client_reports
		WHERE id = $1`
	var r domain.ClientReport
	var sumRaw json.RawMessage
	err := s.pool.QueryRow(ctx, q, id).Scan(
		&r.ID, &r.ClientName, &r.ClientEmail, &r.PlatformID, &r.PeriodStart, &r.PeriodEnd,
		&sumRaw, &r.PDFS3Key, &r.SentAt, &r.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("client report not found")
		}
		return nil, err
	}
	_ = json.Unmarshal(sumRaw, &r.Summary)
	return &r, nil
}

// ListClientReportsByPlatform returns recent accountability reports for a platform.
func (s *Store) ListClientReportsByPlatform(ctx context.Context, platformID string, limit int) ([]domain.ClientReport, error) {
	if limit <= 0 || limit > 50 {
		limit = 12
	}
	const q = `
		SELECT id, client_name, client_email, platform_id, period_start, period_end, summary, pdf_s3_key, sent_at, created_at
		FROM client_reports
		WHERE ($1 = '' OR platform_id::text = $1)
		ORDER BY period_end DESC, created_at DESC
		LIMIT $2`
	rows, err := s.pool.Query(ctx, q, platformID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]domain.ClientReport, 0)
	for rows.Next() {
		var r domain.ClientReport
		var sumRaw json.RawMessage
		if err := rows.Scan(
			&r.ID, &r.ClientName, &r.ClientEmail, &r.PlatformID, &r.PeriodStart, &r.PeriodEnd,
			&sumRaw, &r.PDFS3Key, &r.SentAt, &r.CreatedAt,
		); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(sumRaw, &r.Summary)
		out = append(out, r)
	}
	return out, rows.Err()
}
