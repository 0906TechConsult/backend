// Package postgres implements PostgreSQL persistence repositories and schema migrations.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/jackc/pgx/v5"
)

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

// ListAuditLogsFiltered returns paginated immutable audit log entries with actor metadata and total count.
func (s *Store) ListAuditLogsFiltered(ctx context.Context, limit, offset int, action, resourceType, query string) ([]domain.AuditLog, int, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	const q = `
		SELECT
			a.id,
			a.actor_id,
			COALESCE(u.full_name, ''),
			COALESCE(u.email, ''),
			COALESCE(u.role, ''),
			a.action,
			a.resource_type,
			a.resource_id,
			a.ip_address,
			a.user_agent,
			a.changes,
			a.created_at,
			COUNT(*) OVER() AS total_count
		FROM audit_logs a
		LEFT JOIN users u ON u.id = a.actor_id
		WHERE ($3 = '' OR a.action ILIKE '%' || $3 || '%')
		  AND ($4 = '' OR a.resource_type = $4)
		  AND (
		    $5 = ''
		    OR a.action ILIKE '%' || $5 || '%'
		    OR a.resource_type ILIKE '%' || $5 || '%'
		    OR a.resource_id ILIKE '%' || $5 || '%'
		    OR COALESCE(a.ip_address, '') ILIKE '%' || $5 || '%'
		    OR COALESCE(u.full_name, '') ILIKE '%' || $5 || '%'
		    OR COALESCE(u.email, '') ILIKE '%' || $5 || '%'
		  )
		ORDER BY a.created_at DESC
		LIMIT $1 OFFSET $2`

	rows, err := s.pool.Query(ctx, q, limit, offset, action, resourceType, query)
	if err != nil {
		return nil, 0, fmt.Errorf("list audit logs: %w", err)
	}
	defer rows.Close()

	out := make([]domain.AuditLog, 0)
	total := 0
	for rows.Next() {
		var a domain.AuditLog
		if err := rows.Scan(
			&a.ID,
			&a.ActorID,
			&a.ActorName,
			&a.ActorEmail,
			&a.ActorRole,
			&a.Action,
			&a.ResourceType,
			&a.ResourceID,
			&a.IPAddress,
			&a.UserAgent,
			&a.Changes,
			&a.CreatedAt,
			&total,
		); err != nil {
			return nil, 0, fmt.Errorf("scan audit log: %w", err)
		}
		out = append(out, a)
	}
	return out, total, rows.Err()
}

// ListAuditLogs returns recent audit log entries.
func (s *Store) ListAuditLogs(ctx context.Context, limit, offset int) ([]domain.AuditLog, error) {
	logs, _, err := s.ListAuditLogsFiltered(ctx, limit, offset, "", "", "")
	return logs, err
}

// AssignInquiry assigns an inquiry to a staff/admin/partner user and records an audit log.
func (s *Store) AssignInquiry(ctx context.Context, inquiryID, assigneeID, actorID, ip, ua string) (*domain.Inquiry, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var assigneePtr *string
	if assigneeID != "" {
		assigneePtr = &assigneeID
	}

	const q = `
		UPDATE inquiries
		SET assigned_to = $2
		WHERE id = $1
		RETURNING id, inquiry_type, full_name, email, company, role_title, budget_tier, message, status, assigned_to, COALESCE(idempotency_key, ''), metadata, created_at, updated_at`

	var inq domain.Inquiry
	var iType, iStatus string
	err = tx.QueryRow(ctx, q, inquiryID, assigneePtr).Scan(
		&inq.ID, &iType, &inq.FullName, &inq.Email, &inq.Company,
		&inq.RoleTitle, &inq.BudgetTier, &inq.Message, &iStatus,
		&inq.AssignedTo, &inq.IdempotencyKey, &inq.Metadata, &inq.CreatedAt, &inq.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("inquiry not found")
		}
		return nil, fmt.Errorf("assign inquiry: %w", err)
	}
	inq.InquiryType = domain.InquiryType(iType)
	inq.Status = domain.InquiryStatus(iStatus)

	var actorPtr *string
	if actorID != "" {
		actorPtr = &actorID
	}
	changes, _ := json.Marshal(map[string]string{"assigned_to": assigneeID})
	const insertAudit = `
		INSERT INTO audit_logs (actor_id, action, resource_type, resource_id, ip_address, user_agent, changes)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`
	if _, err := tx.Exec(ctx, insertAudit, actorPtr, "inquiry.assigned", "inquiry", inq.ID, ip, ua, changes); err != nil {
		return nil, fmt.Errorf("insert audit log: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit assign inquiry: %w", err)
	}
	return &inq, nil
}

// UpdateUserStatusAndRole updates a user's role and active status.
func (s *Store) UpdateUserStatusAndRole(ctx context.Context, userID string, role domain.Role, isActive bool) (*domain.User, error) {
	const q = `
		UPDATE users
		SET role = $2, is_active = $3
		WHERE id = $1
		RETURNING id, email, full_name, role, is_active, created_at, updated_at`
	var u domain.User
	var r string
	err := s.pool.QueryRow(ctx, q, userID, string(role), isActive).Scan(
		&u.ID, &u.Email, &u.FullName, &r, &u.IsActive, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("user not found")
		}
		return nil, fmt.Errorf("update user: %w", err)
	}
	u.Role = domain.Role(r)
	return &u, nil
}

// ListAllProjects returns all projects (published and drafts) for admin management.
func (s *Store) ListAllProjects(ctx context.Context) ([]domain.Project, error) {
	const q = `
		SELECT id, slug, title, client_name, industry, summary, challenge, solution, outcomes, cover_s3_key, is_featured, is_published, sort_order, created_at, updated_at
		FROM projects
		ORDER BY sort_order ASC, created_at DESC`
	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list all projects: %w", err)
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

// UpdateProject updates an existing project by ID.
func (s *Store) UpdateProject(ctx context.Context, p *domain.Project) error {
	outcomes := p.Outcomes
	if len(outcomes) == 0 {
		outcomes = json.RawMessage(`[]`)
	}
	const q = `
		UPDATE projects
		SET slug = $2, title = $3, client_name = $4, industry = $5, summary = $6,
		    challenge = $7, solution = $8, outcomes = $9, cover_s3_key = $10,
		    is_featured = $11, is_published = $12, sort_order = $13
		WHERE id = $1
		RETURNING created_at, updated_at`
	err := s.pool.QueryRow(ctx, q,
		p.ID, p.Slug, p.Title, p.ClientName, p.Industry, p.Summary,
		p.Challenge, p.Solution, outcomes, p.CoverS3Key,
		p.IsFeatured, p.IsPublished, p.SortOrder,
	).Scan(&p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.NewNotFoundError("project not found")
		}
		if isUniqueViolation(err) {
			return domain.NewConflictError("project slug already exists")
		}
		return fmt.Errorf("update project: %w", err)
	}
	return nil
}

// ListAllTeam returns all team members (published and hidden) for admin management.
func (s *Store) ListAllTeam(ctx context.Context) ([]domain.TeamMember, error) {
	const q = `
		SELECT id, full_name, role_title, bio, avatar_s3_key, linkedin_url, is_published, sort_order, created_at, updated_at
		FROM team_members
		ORDER BY sort_order ASC, created_at ASC`
	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list all team: %w", err)
	}
	defer rows.Close()

	out := make([]domain.TeamMember, 0)
	for rows.Next() {
		var m domain.TeamMember
		if err := rows.Scan(
			&m.ID, &m.FullName, &m.RoleTitle, &m.Bio, &m.AvatarS3Key,
			&m.LinkedInURL, &m.IsPublished, &m.SortOrder, &m.CreatedAt, &m.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan team member: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// UpdateTeamMember updates an existing team member by ID.
func (s *Store) UpdateTeamMember(ctx context.Context, m *domain.TeamMember) error {
	const q = `
		UPDATE team_members
		SET full_name = $2, role_title = $3, bio = $4, avatar_s3_key = $5,
		    linkedin_url = $6, is_published = $7, sort_order = $8
		WHERE id = $1
		RETURNING created_at, updated_at`
	err := s.pool.QueryRow(ctx, q,
		m.ID, m.FullName, m.RoleTitle, m.Bio, m.AvatarS3Key,
		m.LinkedInURL, m.IsPublished, m.SortOrder,
	).Scan(&m.CreatedAt, &m.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.NewNotFoundError("team member not found")
		}
		return fmt.Errorf("update team member: %w", err)
	}
	return nil
}

// ListAllFAQs returns all FAQs (published and hidden) for admin management.
func (s *Store) ListAllFAQs(ctx context.Context) ([]domain.FAQ, error) {
	const q = `
		SELECT id, category, question, answer, is_published, sort_order, created_at, updated_at
		FROM faqs
		ORDER BY sort_order ASC, created_at ASC`
	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list all faqs: %w", err)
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

// UpdateFAQ updates an existing FAQ by ID.
func (s *Store) UpdateFAQ(ctx context.Context, f *domain.FAQ) error {
	const q = `
		UPDATE faqs
		SET category = $2, question = $3, answer = $4, is_published = $5, sort_order = $6
		WHERE id = $1
		RETURNING created_at, updated_at`
	err := s.pool.QueryRow(ctx, q, f.ID, f.Category, f.Question, f.Answer, f.IsPublished, f.SortOrder).
		Scan(&f.CreatedAt, &f.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.NewNotFoundError("faq not found")
		}
		return fmt.Errorf("update faq: %w", err)
	}
	return nil
}

// ListStalePendingAttachments returns pending attachments older than 24 hours for S3 cleanup.
func (s *Store) ListStalePendingAttachments(ctx context.Context, limit int) ([]domain.Attachment, error) {
	if limit <= 0 {
		limit = 50
	}
	const q = `
		SELECT id, inquiry_id, s3_key, filename, content_type, size_bytes, status, created_at
		FROM attachments
		WHERE status = 'pending' AND created_at < NOW() - INTERVAL '24 hours'
		ORDER BY created_at ASC
		LIMIT $1`
	rows, err := s.pool.Query(ctx, q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]domain.Attachment, 0)
	for rows.Next() {
		var a domain.Attachment
		var status string
		if err := rows.Scan(&a.ID, &a.InquiryID, &a.S3Key, &a.Filename, &a.ContentType, &a.SizeBytes, &status, &a.CreatedAt); err != nil {
			return nil, err
		}
		a.Status = domain.AttachmentStatus(status)
		out = append(out, a)
	}
	return out, rows.Err()
}

// MarkAttachmentDeleted marks an attachment record as deleted after S3 removal.
func (s *Store) MarkAttachmentDeleted(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `UPDATE attachments SET status = 'deleted' WHERE id = $1`, id)
	return err
}

// CreateStaffInvite persists a new single-use staff registration invite.
func (s *Store) CreateStaffInvite(ctx context.Context, inv *domain.StaffInvite) error {
	const q = `
		INSERT INTO staff_invites (email, role, token_hash, invited_by, expires_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, created_at`
	err := s.pool.QueryRow(ctx, q, inv.Email, string(inv.Role), inv.TokenHash, inv.InvitedBy, inv.ExpiresAt).
		Scan(&inv.ID, &inv.CreatedAt)
	if err != nil {
		return fmt.Errorf("insert staff invite: %w", err)
	}
	return nil
}

// GetValidStaffInviteByTokenHash looks up an unused, unexpired staff invite by its SHA-256 token hash.
func (s *Store) GetValidStaffInviteByTokenHash(ctx context.Context, tokenHash string) (*domain.StaffInvite, error) {
	const q = `
		SELECT id, email, role, token_hash, invited_by, expires_at, used_at, created_at
		FROM staff_invites
		WHERE token_hash = $1 AND used_at IS NULL AND expires_at > NOW()`
	var inv domain.StaffInvite
	var role string
	err := s.pool.QueryRow(ctx, q, tokenHash).Scan(
		&inv.ID, &inv.Email, &role, &inv.TokenHash, &inv.InvitedBy, &inv.ExpiresAt, &inv.UsedAt, &inv.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewValidationError("invalid or expired invite code", map[string]string{
				"invite_code": "invalid, already used, or expired",
			})
		}
		return nil, fmt.Errorf("get staff invite: %w", err)
	}
	inv.Role = domain.Role(role)
	return &inv, nil
}

// MarkStaffInviteUsed marks a staff invite as consumed.
func (s *Store) MarkStaffInviteUsed(ctx context.Context, id string) error {
	const q = `UPDATE staff_invites SET used_at = NOW() WHERE id = $1 AND used_at IS NULL`
	_, err := s.pool.Exec(ctx, q, id)
	return err
}

// ListStaffInvites returns recent staff registration invites for admin review.
func (s *Store) ListStaffInvites(ctx context.Context) ([]domain.StaffInvite, error) {
	const q = `
		SELECT id, email, role, token_hash, invited_by, expires_at, used_at, created_at
		FROM staff_invites
		ORDER BY created_at DESC
		LIMIT 100`
	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list staff invites: %w", err)
	}
	defer rows.Close()

	out := make([]domain.StaffInvite, 0)
	for rows.Next() {
		var inv domain.StaffInvite
		var role string
		if err := rows.Scan(
			&inv.ID, &inv.Email, &role, &inv.TokenHash, &inv.InvitedBy, &inv.ExpiresAt, &inv.UsedAt, &inv.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan staff invite: %w", err)
		}
		inv.Role = domain.Role(role)
		out = append(out, inv)
	}
	return out, rows.Err()
}
