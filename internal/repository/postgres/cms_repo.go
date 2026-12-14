package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/jackc/pgx/v5"
)

// SeedDefaultCMSContent idempotently seeds baseline site settings, projects, and FAQs.
func (s *Store) SeedDefaultCMSContent(ctx context.Context) error {
	const seedSettings = `
		INSERT INTO site_settings (key, value) VALUES
			('hero', '{"headline":"Enterprise Engineering Built for Scale","subheadline":"0906 Technologies partners with founders, institutional investors, and global enterprises to architect resilient Go platforms, AI data pipelines, and cloud infrastructure.","cta_primary":"Start a Conversation","cta_secondary":"Explore Capabilities"}'::jsonb),
			('company', '{"name":"0906 Technologies","email":"founders@0906tech.com","tagline":"Enterprise Engineering & Advisory","locations":["San Francisco","London","Lagos"]}'::jsonb),
			('email_branding', '{"sender_name":"0906 Partner Desk","sender_title":"Enterprise Engineering & Advisory","signature_image_url":"","signature_s3_key":"","logo_image_url":"","company_name":"0906 Technologies","company_legal_name":"0906 Technologies Limited","compliance_note":"This official communication was transmitted via 0906 Technologies Enterprise Systems. NDPR & GDPR compliant data processing.","privacy_policy_url":"https://0906tech.com/privacy","unsubscribe_url":"https://0906tech.com/unsubscribe","social_links":{"linkedin":"https://linkedin.com","x":"https://x.com"}}'::jsonb)
		ON CONFLICT (key) DO NOTHING`
	if _, err := s.pool.Exec(ctx, seedSettings); err != nil {
		return fmt.Errorf("seed site_settings: %w", err)
	}

	const seedProjects = `
		INSERT INTO projects (slug, title, client_name, industry, summary, outcomes, is_featured, is_published, sort_order)
		VALUES
			(
				'high-throughput-fintech-core',
				'Multi-Region Payment & Ledger Core',
				'Institutional Fintech Partner',
				'Financial Services',
				'Re-architected a legacy monolith into a zero-downtime Go + PostgreSQL + Redis event-driven ledger handling 15,000+ TPS.',
				'["99.995% Uptime SLA", "62% Lower Cloud Spend", "Zero Data Loss Failover"]'::jsonb,
				TRUE,
				TRUE,
				1
			),
			(
				'enterprise-ai-knowledge-mesh',
				'Enterprise AI Data & Retrieval Mesh',
				'Global SaaS Enterprise',
				'Enterprise AI',
				'Built secure, tenant-isolated ingestion pipelines and real-time synchronization across S3, Postgres, and vector indexes.',
				'["Sub-120ms P99 Retrieval", "SOC2-Ready Audit Trails", "Automated CI/CD"]'::jsonb,
				TRUE,
				TRUE,
				2
			)
		ON CONFLICT (slug) DO NOTHING`
	if _, err := s.pool.Exec(ctx, seedProjects); err != nil {
		return fmt.Errorf("seed projects: %w", err)
	}

	const seedFAQs = `
		INSERT INTO faqs (category, question, answer, is_published, sort_order)
		SELECT 'general', 'How quickly can 0906 Technologies engage on an enterprise build?', 'Senior partners respond within one business day and can kick off architecture discovery within the same week.', TRUE, 1
		WHERE NOT EXISTS (SELECT 1 FROM faqs LIMIT 1)`
	if _, err := s.pool.Exec(ctx, seedFAQs); err != nil {
		return fmt.Errorf("seed faqs: %w", err)
	}

	return nil
}

// GetSiteSettings returns all site configuration settings keyed by setting name.
func (s *Store) GetSiteSettings(ctx context.Context) (map[string]json.RawMessage, error) {
	const q = `SELECT key, value FROM site_settings`
	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list site_settings: %w", err)
	}
	defer rows.Close()

	out := make(map[string]json.RawMessage)
	for rows.Next() {
		var k string
		var v json.RawMessage
		if err := rows.Scan(&k, &v); err != nil {
			return nil, fmt.Errorf("scan site_setting: %w", err)
		}
		out[k] = v
	}
	return out, rows.Err()
}

// GetEmailBranding loads the email_branding configuration from site_settings.
func (s *Store) GetEmailBranding(ctx context.Context) (*domain.EmailBranding, error) {
	const q = `SELECT value FROM site_settings WHERE key = 'email_branding'`
	var raw json.RawMessage
	err := s.pool.QueryRow(ctx, q).Scan(&raw)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return &domain.EmailBranding{
				CompanyName:      "0906 Technologies",
				CompanyLegalName: "0906 Technologies Limited",
				ComplianceNote:   "This official communication was transmitted via 0906 Technologies Enterprise Systems. NDPR & GDPR compliant data processing.",
			}, nil
		}
		return nil, fmt.Errorf("get email_branding: %w", err)
	}
	var b domain.EmailBranding
	if err := json.Unmarshal(raw, &b); err != nil {
		return nil, fmt.Errorf("unmarshal email_branding: %w", err)
	}
	return &b, nil
}

// UpsertSiteSetting inserts or updates a site setting by key.
func (s *Store) UpsertSiteSetting(ctx context.Context, key string, value json.RawMessage) (*domain.SiteSetting, error) {
	const q = `
		INSERT INTO site_settings (key, value)
		VALUES ($1, $2)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value
		RETURNING key, value, updated_at`
	var res domain.SiteSetting
	if err := s.pool.QueryRow(ctx, q, key, value).Scan(&res.Key, &res.Value, &res.UpdatedAt); err != nil {
		return nil, fmt.Errorf("upsert site_setting: %w", err)
	}
	return &res, nil
}

// ListPublishedProjects returns all published projects ordered by featured status and sort order.
func (s *Store) ListPublishedProjects(ctx context.Context) ([]domain.Project, error) {
	const q = `
		SELECT id, slug, title, client_name, industry, summary, challenge, solution, outcomes, cover_s3_key, is_featured, is_published, sort_order, created_at, updated_at
		FROM projects
		WHERE is_published = TRUE
		ORDER BY is_featured DESC, sort_order ASC, created_at DESC`
	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	defer rows.Close()

	out := make([]domain.Project, 0)
	for rows.Next() {
		var p domain.Project
		if err := rows.Scan(
			&p.ID, &p.Slug, &p.Title, &p.ClientName, &p.Industry, &p.Summary,
			&p.Challenge, &p.Solution, &p.Outcomes, &p.CoverS3Key,
			&p.IsFeatured, &p.IsPublished, &p.SortOrder, &p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan project: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetProjectBySlug returns a single published project by its URL slug.
func (s *Store) GetProjectBySlug(ctx context.Context, slug string) (*domain.Project, error) {
	const q = `
		SELECT id, slug, title, client_name, industry, summary, challenge, solution, outcomes, cover_s3_key, is_featured, is_published, sort_order, created_at, updated_at
		FROM projects
		WHERE slug = $1 AND is_published = TRUE`
	var p domain.Project
	err := s.pool.QueryRow(ctx, q, slug).Scan(
		&p.ID, &p.Slug, &p.Title, &p.ClientName, &p.Industry, &p.Summary,
		&p.Challenge, &p.Solution, &p.Outcomes, &p.CoverS3Key,
		&p.IsFeatured, &p.IsPublished, &p.SortOrder, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("project not found")
		}
		return nil, fmt.Errorf("get project: %w", err)
	}
	return &p, nil
}

// CreateProject inserts a new case study project record.
func (s *Store) CreateProject(ctx context.Context, p *domain.Project) error {
	outcomes := p.Outcomes
	if len(outcomes) == 0 {
		outcomes = json.RawMessage(`[]`)
	}
	const q = `
		INSERT INTO projects (slug, title, client_name, industry, summary, challenge, solution, outcomes, cover_s3_key, is_featured, is_published, sort_order)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		RETURNING id, created_at, updated_at`
	err := s.pool.QueryRow(ctx, q,
		p.Slug, p.Title, p.ClientName, p.Industry, p.Summary, p.Challenge,
		p.Solution, outcomes, p.CoverS3Key, p.IsFeatured, p.IsPublished, p.SortOrder,
	).Scan(&p.ID, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return domain.NewConflictError("project slug already exists")
		}
		return fmt.Errorf("insert project: %w", err)
	}
	return nil
}

// DeleteProject deletes a project by ID.
func (s *Store) DeleteProject(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM projects WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete project: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.NewNotFoundError("project not found")
	}
	return nil
}

// ListPublishedTeam returns all published team members ordered by sort order.
func (s *Store) ListPublishedTeam(ctx context.Context) ([]domain.TeamMember, error) {
	const q = `
		SELECT id, full_name, role_title, bio, avatar_s3_key, linkedin_url, is_published, sort_order, created_at, updated_at
		FROM team_members
		WHERE is_published = TRUE
		ORDER BY sort_order ASC, created_at ASC`
	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list team_members: %w", err)
	}
	defer rows.Close()

	out := make([]domain.TeamMember, 0)
	for rows.Next() {
		var m domain.TeamMember
		if err := rows.Scan(
			&m.ID, &m.FullName, &m.RoleTitle, &m.Bio, &m.AvatarS3Key,
			&m.LinkedInURL, &m.IsPublished, &m.SortOrder, &m.CreatedAt, &m.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan team_member: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// CreateTeamMember inserts a new team member profile.
func (s *Store) CreateTeamMember(ctx context.Context, m *domain.TeamMember) error {
	const q = `
		INSERT INTO team_members (full_name, role_title, bio, avatar_s3_key, linkedin_url, is_published, sort_order)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, created_at, updated_at`
	return s.pool.QueryRow(ctx, q,
		m.FullName, m.RoleTitle, m.Bio, m.AvatarS3Key, m.LinkedInURL, m.IsPublished, m.SortOrder,
	).Scan(&m.ID, &m.CreatedAt, &m.UpdatedAt)
}

// DeleteTeamMember deletes a team member by ID.
func (s *Store) DeleteTeamMember(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM team_members WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete team_member: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.NewNotFoundError("team member not found")
	}
	return nil
}

// ListPublishedFAQs returns all published FAQ items ordered by sort order.
func (s *Store) ListPublishedFAQs(ctx context.Context) ([]domain.FAQ, error) {
	const q = `
		SELECT id, category, question, answer, is_published, sort_order, created_at, updated_at
		FROM faqs
		WHERE is_published = TRUE
		ORDER BY sort_order ASC, created_at ASC`
	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list faqs: %w", err)
	}
	defer rows.Close()

	out := make([]domain.FAQ, 0)
	for rows.Next() {
		var f domain.FAQ
		if err := rows.Scan(&f.ID, &f.Category, &f.Question, &f.Answer, &f.IsPublished, &f.SortOrder, &f.CreatedAt, &f.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan faq: %w", err)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// CreateFAQ inserts a new FAQ item.
func (s *Store) CreateFAQ(ctx context.Context, f *domain.FAQ) error {
	const q = `
		INSERT INTO faqs (category, question, answer, is_published, sort_order)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, created_at, updated_at`
	return s.pool.QueryRow(ctx, q, f.Category, f.Question, f.Answer, f.IsPublished, f.SortOrder).
		Scan(&f.ID, &f.CreatedAt, &f.UpdatedAt)
}

// DeleteFAQ deletes an FAQ item by ID.
func (s *Store) DeleteFAQ(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM faqs WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete faq: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.NewNotFoundError("faq not found")
	}
	return nil
}

// UpsertSubscriber inserts or reactivates a newsletter subscriber.
func (s *Store) UpsertSubscriber(ctx context.Context, email, subType string) (*domain.Subscriber, error) {
	const q = `
		INSERT INTO subscribers (email, subscriber_type, status)
		VALUES ($1, $2, 'active')
		ON CONFLICT (email) DO UPDATE SET subscriber_type = EXCLUDED.subscriber_type, status = 'active'
		RETURNING id, email, subscriber_type, status, created_at, updated_at`
	var sub domain.Subscriber
	if err := s.pool.QueryRow(ctx, q, email, subType).Scan(
		&sub.ID, &sub.Email, &sub.SubscriberType, &sub.Status, &sub.CreatedAt, &sub.UpdatedAt,
	); err != nil {
		return nil, fmt.Errorf("upsert subscriber: %w", err)
	}
	return &sub, nil
}

// ListSubscribers returns paginated subscribers ordered by creation time.
func (s *Store) ListSubscribers(ctx context.Context, limit, offset int) ([]domain.Subscriber, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	const q = `
		SELECT id, email, subscriber_type, status, created_at, updated_at
		FROM subscribers
		ORDER BY created_at DESC
		LIMIT $1 OFFSET $2`
	rows, err := s.pool.Query(ctx, q, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list subscribers: %w", err)
	}
	defer rows.Close()

	out := make([]domain.Subscriber, 0)
	for rows.Next() {
		var sub domain.Subscriber
		if err := rows.Scan(&sub.ID, &sub.Email, &sub.SubscriberType, &sub.Status, &sub.CreatedAt, &sub.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan subscriber: %w", err)
		}
		out = append(out, sub)
	}
	return out, rows.Err()
}
