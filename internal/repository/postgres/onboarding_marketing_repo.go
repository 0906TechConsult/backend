package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/jackc/pgx/v5"
)

// CreateOnboardingInvite inserts a new client onboarding invite token.
func (s *Store) CreateOnboardingInvite(ctx context.Context, inv *domain.OnboardingInvite) error {
	if len(inv.PresetScope) == 0 {
		inv.PresetScope = json.RawMessage(`[]`)
	}
	const q = `
		INSERT INTO onboarding_invites (token, company_name, contact_email, preset_scope, notes, expires_at, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, created_at`
	return s.pool.QueryRow(ctx, q,
		inv.Token, inv.CompanyName, inv.ContactEmail, inv.PresetScope, inv.Notes, inv.ExpiresAt, inv.CreatedBy,
	).Scan(&inv.ID, &inv.CreatedAt)
}

// ListOnboardingInvites returns paginated onboarding invites.
func (s *Store) ListOnboardingInvites(ctx context.Context, limit, offset int) ([]domain.OnboardingInvite, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	const q = `
		SELECT id, token, company_name, contact_email, preset_scope, notes, expires_at, used_at, created_by, created_at
		FROM onboarding_invites
		ORDER BY created_at DESC
		LIMIT $1 OFFSET $2`
	rows, err := s.pool.Query(ctx, q, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []domain.OnboardingInvite
	for rows.Next() {
		var inv domain.OnboardingInvite
		if err := rows.Scan(
			&inv.ID, &inv.Token, &inv.CompanyName, &inv.ContactEmail,
			&inv.PresetScope, &inv.Notes, &inv.ExpiresAt, &inv.UsedAt, &inv.CreatedBy, &inv.CreatedAt,
		); err != nil {
			return nil, err
		}
		items = append(items, inv)
	}
	if items == nil {
		items = []domain.OnboardingInvite{}
	}
	return items, rows.Err()
}

// GetOnboardingInviteByToken looks up an onboarding invite by its token.
func (s *Store) GetOnboardingInviteByToken(ctx context.Context, token string) (*domain.OnboardingInvite, error) {
	const q = `
		SELECT id, token, company_name, contact_email, preset_scope, notes, expires_at, used_at, created_by, created_at
		FROM onboarding_invites
		WHERE token = $1`
	var inv domain.OnboardingInvite
	err := s.pool.QueryRow(ctx, q, token).Scan(
		&inv.ID, &inv.Token, &inv.CompanyName, &inv.ContactEmail,
		&inv.PresetScope, &inv.Notes, &inv.ExpiresAt, &inv.UsedAt, &inv.CreatedBy, &inv.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &inv, nil
}

// CreateClientOnboarding inserts a client onboarding registration and marks any invite token used.
func (s *Store) CreateClientOnboarding(ctx context.Context, ob *domain.ClientOnboarding) error {
	if len(ob.ProjectScope) == 0 {
		ob.ProjectScope = json.RawMessage(`[]`)
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const q = `
		INSERT INTO client_onboardings (
			invite_token, company_name, industry, website, contact_name, contact_email,
			contact_phone, location, project_scope, goals, timeline, budget_tier, marketing_opt_in, status
		)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
		RETURNING id, created_at, updated_at`
	if err := tx.QueryRow(ctx, q,
		ob.InviteToken, ob.CompanyName, ob.Industry, ob.Website, ob.ContactName, ob.ContactEmail,
		ob.ContactPhone, ob.Location, ob.ProjectScope, ob.Goals, ob.Timeline, ob.BudgetTier,
		ob.MarketingOptIn, ob.Status,
	).Scan(&ob.ID, &ob.CreatedAt, &ob.UpdatedAt); err != nil {
		return fmt.Errorf("insert client_onboarding: %w", err)
	}

	if ob.InviteToken != "" {
		if _, err := tx.Exec(ctx,
			`UPDATE onboarding_invites SET used_at = NOW() WHERE token = $1 AND used_at IS NULL`,
			ob.InviteToken,
		); err != nil {
			return fmt.Errorf("mark invite used: %w", err)
		}
	}

	return tx.Commit(ctx)
}

// ListClientOnboardings returns paginated client onboarding registrations filtered by status.
func (s *Store) ListClientOnboardings(ctx context.Context, status string, limit, offset int) ([]domain.ClientOnboarding, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	status = strings.TrimSpace(status)

	const q = `
		SELECT id, invite_token, company_name, industry, website, contact_name, contact_email,
		       contact_phone, location, project_scope, goals, timeline, budget_tier,
		       marketing_opt_in, status, created_at, updated_at
		FROM client_onboardings
		WHERE ($1 = '' OR status = $1)
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3`
	rows, err := s.pool.Query(ctx, q, status, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []domain.ClientOnboarding
	for rows.Next() {
		var ob domain.ClientOnboarding
		if err := rows.Scan(
			&ob.ID, &ob.InviteToken, &ob.CompanyName, &ob.Industry, &ob.Website,
			&ob.ContactName, &ob.ContactEmail, &ob.ContactPhone, &ob.Location,
			&ob.ProjectScope, &ob.Goals, &ob.Timeline, &ob.BudgetTier,
			&ob.MarketingOptIn, &ob.Status, &ob.CreatedAt, &ob.UpdatedAt,
		); err != nil {
			return nil, err
		}
		items = append(items, ob)
	}
	if items == nil {
		items = []domain.ClientOnboarding{}
	}
	return items, rows.Err()
}

// UpdateOnboardingStatus updates a client onboarding status.
func (s *Store) UpdateOnboardingStatus(ctx context.Context, id string, status domain.OnboardingStatus) (*domain.ClientOnboarding, error) {
	const q = `
		UPDATE client_onboardings
		SET status = $2
		WHERE id = $1
		RETURNING id, invite_token, company_name, industry, website, contact_name, contact_email,
		          contact_phone, location, project_scope, goals, timeline, budget_tier,
		          marketing_opt_in, status, created_at, updated_at`
	var ob domain.ClientOnboarding
	err := s.pool.QueryRow(ctx, q, id, status).Scan(
		&ob.ID, &ob.InviteToken, &ob.CompanyName, &ob.Industry, &ob.Website,
		&ob.ContactName, &ob.ContactEmail, &ob.ContactPhone, &ob.Location,
		&ob.ProjectScope, &ob.Goals, &ob.Timeline, &ob.BudgetTier,
		&ob.MarketingOptIn, &ob.Status, &ob.CreatedAt, &ob.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &ob, nil
}

// DeleteClientOnboarding permanently removes a client onboarding record by ID.
func (s *Store) DeleteClientOnboarding(ctx context.Context, id string) error {
	const q = `DELETE FROM client_onboardings WHERE id = $1`
	ct, err := s.pool.Exec(ctx, q, id)
	if err != nil {
		return fmt.Errorf("delete client onboarding: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return domain.NewNotFoundError("client onboarding not found")
	}
	return nil
}

// ListMarketingRecipients returns distinct active emails matching the target audience segment.
func (s *Store) ListMarketingRecipients(ctx context.Context, segment string) ([]string, error) {
	segment = strings.ToLower(strings.TrimSpace(segment))
	const q = `
		SELECT DISTINCT LOWER(email) AS email
		FROM (
			SELECT email FROM subscribers
			WHERE status = 'active' AND ($1 = 'all' OR subscriber_type = $1)
			UNION ALL
			SELECT contact_email AS email FROM client_onboardings
			WHERE marketing_opt_in = TRUE AND ($1 = 'all' OR $1 = 'enterprise')
		) AS audience
		ORDER BY email ASC`
	rows, err := s.pool.Query(ctx, q, segment)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var emails []string
	for rows.Next() {
		var e string
		if err := rows.Scan(&e); err != nil {
			return nil, err
		}
		emails = append(emails, e)
	}
	return emails, rows.Err()
}

// BulkUpsertSubscribers inserts or reactivates multiple validated marketing subscribers.
func (s *Store) BulkUpsertSubscribers(ctx context.Context, emails []string, subscriberType string) (int, error) {
	if len(emails) == 0 {
		return 0, nil
	}
	if subscriberType == "" {
		subscriberType = "general"
	}
	const q = `
		INSERT INTO subscribers (email, subscriber_type, status)
		VALUES (LOWER($1), $2, 'active')
		ON CONFLICT (email) DO UPDATE
		SET status = 'active', updated_at = NOW()`
	count := 0
	for _, em := range emails {
		if _, err := s.pool.Exec(ctx, q, em, subscriberType); err == nil {
			count++
		}
	}
	return count, nil
}

// CreateEmailCampaign inserts an email campaign record.
func (s *Store) CreateEmailCampaign(ctx context.Context, c *domain.EmailCampaign) error {
	const q = `
		INSERT INTO email_campaigns (subject, audience_segment, headline, body_html, cta_label, cta_url, recipient_count, status, sent_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, sent_at, created_at`
	return s.pool.QueryRow(ctx, q,
		c.Subject, c.AudienceSegment, c.Headline, c.BodyHTML, c.CTALabel, c.CTAURL,
		c.RecipientCount, c.Status, c.SentBy,
	).Scan(&c.ID, &c.SentAt, &c.CreatedAt)
}

// CreateEmailCampaignWithOutbox atomically persists a queued campaign and its outbox event.
func (s *Store) CreateEmailCampaignWithOutbox(ctx context.Context, c *domain.EmailCampaign) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const q = `
		INSERT INTO email_campaigns (subject, audience_segment, headline, body_html, cta_label, cta_url, recipient_count, status, sent_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, sent_at, created_at`
	if err := tx.QueryRow(ctx, q,
		c.Subject, c.AudienceSegment, c.Headline, c.BodyHTML, c.CTALabel, c.CTAURL,
		c.RecipientCount, c.Status, c.SentBy,
	).Scan(&c.ID, &c.SentAt, &c.CreatedAt); err != nil {
		return err
	}

	payload, err := json.Marshal(c)
	if err != nil {
		return err
	}
	const outboxQ = `
		INSERT INTO outbox_events (aggregate_type, aggregate_id, event_type, payload)
		VALUES ('email_campaign', $1, 'campaign.queued', $2)`
	if _, err := tx.Exec(ctx, outboxQ, c.ID, payload); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// UpdateEmailCampaignDelivery updates recipient count and final delivery status after worker processing.
func (s *Store) UpdateEmailCampaignDelivery(ctx context.Context, id string, recipientCount int, status string) error {
	const q = `UPDATE email_campaigns SET recipient_count = $2, status = $3, sent_at = NOW() WHERE id = $1`
	_, err := s.pool.Exec(ctx, q, id, recipientCount, status)
	return err
}

// EmitOutboxEvent inserts a transactional outbox event for asynchronous worker processing.
func (s *Store) EmitOutboxEvent(ctx context.Context, aggregateType, aggregateID, eventType string, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	const q = `
		INSERT INTO outbox_events (aggregate_type, aggregate_id, event_type, payload)
		VALUES ($1, $2, $3, $4)`
	_, err = s.pool.Exec(ctx, q, aggregateType, aggregateID, eventType, raw)
	return err
}

// RecordAuditLog writes an immutable audit log entry for administrative or financial mutations.
func (s *Store) RecordAuditLog(ctx context.Context, actorID, action, resourceType, resourceID, ip, ua string, changes any) error {
	raw, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	var actorPtr *string
	if strings.TrimSpace(actorID) != "" {
		actorPtr = &actorID
	}
	const q = `
		INSERT INTO audit_logs (actor_id, action, resource_type, resource_id, ip_address, user_agent, changes)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`
	_, err = s.pool.Exec(ctx, q, actorPtr, action, resourceType, resourceID, ip, ua, raw)
	return err
}

// ListEmailCampaigns returns paginated email campaigns ordered by creation time.
func (s *Store) ListEmailCampaigns(ctx context.Context, limit, offset int) ([]domain.EmailCampaign, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	const q = `
		SELECT id, subject, audience_segment, headline, body_html, cta_label, cta_url,
		       recipient_count, status, sent_by, sent_at, created_at
		FROM email_campaigns
		ORDER BY created_at DESC
		LIMIT $1 OFFSET $2`
	rows, err := s.pool.Query(ctx, q, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []domain.EmailCampaign
	for rows.Next() {
		var c domain.EmailCampaign
		if err := rows.Scan(
			&c.ID, &c.Subject, &c.AudienceSegment, &c.Headline, &c.BodyHTML,
			&c.CTALabel, &c.CTAURL, &c.RecipientCount, &c.Status, &c.SentBy,
			&c.SentAt, &c.CreatedAt,
		); err != nil {
			return nil, err
		}
		items = append(items, c)
	}
	if items == nil {
		items = []domain.EmailCampaign{}
	}
	return items, rows.Err()
}

// CreateFinancialRecord inserts a new invoice or financial record.
func (s *Store) CreateFinancialRecord(ctx context.Context, r *domain.FinancialRecord) error {
	const q = `
		INSERT INTO financial_records (invoice_number, client_name, description, currency, amount_cents, status, due_date, paid_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7::date, CASE WHEN $6 = 'paid' THEN NOW() ELSE NULL END)
		RETURNING id, paid_at, created_at, updated_at`
	return s.pool.QueryRow(ctx, q,
		r.InvoiceNumber, r.ClientName, r.Description, r.Currency, r.AmountCents, r.Status, r.DueDate,
	).Scan(&r.ID, &r.PaidAt, &r.CreatedAt, &r.UpdatedAt)
}

// MarkOverdueFinancialRecords transitions past-due pending invoices to overdue.
func (s *Store) MarkOverdueFinancialRecords(ctx context.Context) (int64, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE financial_records
		SET status = 'overdue'
		WHERE status = 'pending' AND due_date < CURRENT_DATE`)
	if err != nil {
		return 0, fmt.Errorf("mark overdue financial records: %w", err)
	}
	return tag.RowsAffected(), nil
}

// ListFinancialRecords returns paginated financial records filtered by status.
func (s *Store) ListFinancialRecords(ctx context.Context, status string, limit, offset int) ([]domain.FinancialRecord, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	status = strings.TrimSpace(status)

	const q = `
		SELECT id, invoice_number, client_name, description, currency, amount_cents, status, due_date::text, paid_at, created_at, updated_at
		FROM financial_records
		WHERE ($1 = '' OR status = $1)
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3`
	rows, err := s.pool.Query(ctx, q, status, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []domain.FinancialRecord
	for rows.Next() {
		var rec domain.FinancialRecord
		if err := rows.Scan(
			&rec.ID, &rec.InvoiceNumber, &rec.ClientName, &rec.Description,
			&rec.Currency, &rec.AmountCents, &rec.Status, &rec.DueDate,
			&rec.PaidAt, &rec.CreatedAt, &rec.UpdatedAt,
		); err != nil {
			return nil, err
		}
		items = append(items, rec)
	}
	if items == nil {
		items = []domain.FinancialRecord{}
	}
	return items, rows.Err()
}

// UpdateFinancialStatus updates an invoice status and sets paid_at when marked paid.
func (s *Store) UpdateFinancialStatus(ctx context.Context, id string, status domain.FinancialStatus) (*domain.FinancialRecord, error) {
	const q = `
		UPDATE financial_records
		SET status = $2,
		    paid_at = CASE WHEN $2 = 'paid' THEN COALESCE(paid_at, NOW()) ELSE NULL END
		WHERE id = $1
		RETURNING id, invoice_number, client_name, description, currency, amount_cents, status, due_date::text, paid_at, created_at, updated_at`
	var rec domain.FinancialRecord
	err := s.pool.QueryRow(ctx, q, id, status).Scan(
		&rec.ID, &rec.InvoiceNumber, &rec.ClientName, &rec.Description,
		&rec.Currency, &rec.AmountCents, &rec.Status, &rec.DueDate,
		&rec.PaidAt, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &rec, nil
}
