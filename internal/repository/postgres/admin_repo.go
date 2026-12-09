package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/jackc/pgx/v5"
)

// SeedDefaultServices idempotently inserts baseline company service offerings on startup.
func (s *Store) SeedDefaultServices(ctx context.Context) error {
	const q = `
		INSERT INTO services (slug, title, summary, deliverables, is_published, sort_order)
		VALUES
			(
				'enterprise-architecture',
				'Enterprise Backend & Cloud Architecture',
				'High-throughput Go microservices, PostgreSQL data modeling, Redis synchronization, and zero-downtime cloud deployments.',
				'["System Architecture Blueprint", "Go & PostgreSQL Core", "CI/CD & Observability"]'::jsonb,
				TRUE,
				1
			),
			(
				'ai-data-platforms',
				'AI & Data Engineering Platforms',
				'Production data pipelines, event-driven synchronization, and secure enterprise API integrations.',
				'["Event-Driven Pipelines", "Security & Compliance Controls", "SLA Monitoring"]'::jsonb,
				TRUE,
				2
			),
			(
				'fractional-cto-advisory',
				'Technical Due Diligence & Advisory',
				'Architecture audits, scalability roadmaps, and engineering leadership for founders and institutional investors.',
				'["Architecture Audit", "Scalability & Cost Review", "Executive Roadmap"]'::jsonb,
				TRUE,
				3
			)
		ON CONFLICT (slug) DO NOTHING`
	_, err := s.pool.Exec(ctx, q)
	return err
}

// EnsureBootstrapAdmin idempotently creates an initial admin account if configured via env.
func (s *Store) EnsureBootstrapAdmin(ctx context.Context, email, fullName, passwordHash string) error {
	const q = `
		INSERT INTO users (email, full_name, password_hash, role, is_active)
		VALUES ($1, $2, $3, 'admin', TRUE)
		ON CONFLICT (email) DO NOTHING`
	_, err := s.pool.Exec(ctx, q, email, fullName, passwordHash)
	return err
}

// ListAllServices returns all services (published and unpublished) for admin management.
func (s *Store) ListAllServices(ctx context.Context) ([]domain.Service, error) {
	const q = `
		SELECT id, slug, title, summary, deliverables, is_published, sort_order, created_at, updated_at
		FROM services
		ORDER BY sort_order ASC, created_at ASC`

	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list all services: %w", err)
	}
	defer rows.Close()

	out := make([]domain.Service, 0)
	for rows.Next() {
		var svc domain.Service
		if err := rows.Scan(
			&svc.ID, &svc.Slug, &svc.Title, &svc.Summary, &svc.Deliverables,
			&svc.IsPublished, &svc.SortOrder, &svc.CreatedAt, &svc.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan service: %w", err)
		}
		out = append(out, svc)
	}
	return out, rows.Err()
}

// CreateService inserts a new company service offering.
func (s *Store) CreateService(ctx context.Context, svc *domain.Service) error {
	deliverables := svc.Deliverables
	if len(deliverables) == 0 {
		deliverables = json.RawMessage(`[]`)
	}
	const q = `
		INSERT INTO services (slug, title, summary, deliverables, is_published, sort_order)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, created_at, updated_at`
	err := s.pool.QueryRow(ctx, q, svc.Slug, svc.Title, svc.Summary, deliverables, svc.IsPublished, svc.SortOrder).
		Scan(&svc.ID, &svc.CreatedAt, &svc.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return domain.NewConflictError("service slug already exists")
		}
		return fmt.Errorf("insert service: %w", err)
	}
	return nil
}

// UpdateService updates an existing service offering by ID.
func (s *Store) UpdateService(ctx context.Context, svc *domain.Service) error {
	deliverables := svc.Deliverables
	if len(deliverables) == 0 {
		deliverables = json.RawMessage(`[]`)
	}
	const q = `
		UPDATE services
		SET slug = $2, title = $3, summary = $4, deliverables = $5, is_published = $6, sort_order = $7
		WHERE id = $1
		RETURNING created_at, updated_at`
	err := s.pool.QueryRow(ctx, q, svc.ID, svc.Slug, svc.Title, svc.Summary, deliverables, svc.IsPublished, svc.SortOrder).
		Scan(&svc.CreatedAt, &svc.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.NewNotFoundError("service not found")
		}
		if isUniqueViolation(err) {
			return domain.NewConflictError("service slug already exists")
		}
		return fmt.Errorf("update service: %w", err)
	}
	return nil
}

// DeleteService removes a service offering by ID.
func (s *Store) DeleteService(ctx context.Context, id string) error {
	const q = `DELETE FROM services WHERE id = $1`
	tag, err := s.pool.Exec(ctx, q, id)
	if err != nil {
		return fmt.Errorf("delete service: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.NewNotFoundError("service not found")
	}
	return nil
}

// ListUsers returns staff/admin/partner accounts.
func (s *Store) ListUsers(ctx context.Context, limit, offset int) ([]domain.User, error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	if offset < 0 {
		offset = 0
	}
	const q = `
		SELECT id, email, full_name, role, is_active, created_at, updated_at
		FROM users
		ORDER BY created_at DESC
		LIMIT $1 OFFSET $2`

	rows, err := s.pool.Query(ctx, q, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	defer rows.Close()

	out := make([]domain.User, 0)
	for rows.Next() {
		var u domain.User
		var role string
		if err := rows.Scan(&u.ID, &u.Email, &u.FullName, &role, &u.IsActive, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan user: %w", err)
		}
		u.Role = domain.Role(role)
		out = append(out, u)
	}
	return out, rows.Err()
}

// GetAttachmentByID retrieves an attachment record by ID.
func (s *Store) GetAttachmentByID(ctx context.Context, id string) (*domain.Attachment, error) {
	const q = `
		SELECT id, inquiry_id, s3_key, filename, content_type, size_bytes, status, created_at
		FROM attachments
		WHERE id = $1`
	var a domain.Attachment
	var status string
	err := s.pool.QueryRow(ctx, q, id).Scan(
		&a.ID, &a.InquiryID, &a.S3Key, &a.Filename, &a.ContentType, &a.SizeBytes, &status, &a.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("attachment not found")
		}
		return nil, fmt.Errorf("get attachment: %w", err)
	}
	a.Status = domain.AttachmentStatus(status)
	return &a, nil
}

// ListAuditLogs returns recent audit log entries.
func (s *Store) ListAuditLogs(ctx context.Context, limit, offset int) ([]domain.AuditLog, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	const q = `
		SELECT id, actor_id, action, resource_type, resource_id, ip_address, user_agent, changes, created_at
		FROM audit_logs
		ORDER BY created_at DESC
		LIMIT $1 OFFSET $2`

	rows, err := s.pool.Query(ctx, q, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list audit logs: %w", err)
	}
	defer rows.Close()

	out := make([]domain.AuditLog, 0)
	for rows.Next() {
		var a domain.AuditLog
		if err := rows.Scan(&a.ID, &a.ActorID, &a.Action, &a.ResourceType, &a.ResourceID, &a.IPAddress, &a.UserAgent, &a.Changes, &a.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan audit log: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
