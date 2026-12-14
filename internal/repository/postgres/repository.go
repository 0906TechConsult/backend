package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store implements PostgreSQL persistence using pgxpool and transactional outbox.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore creates a PostgreSQL Store backed by the given connection pool.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Ping verifies PostgreSQL connectivity for readiness probes.
func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

// CreateUser inserts a new user record.
func (s *Store) CreateUser(ctx context.Context, u *domain.User) error {
	const q = `
		INSERT INTO users (email, full_name, password_hash, role, is_active)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, created_at, updated_at`

	err := s.pool.QueryRow(ctx, q, u.Email, u.FullName, u.PasswordHash, string(u.Role), u.IsActive).
		Scan(&u.ID, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return domain.NewConflictError("email already exists")
		}
		return fmt.Errorf("insert user: %w", err)
	}
	return nil
}

// GetUserByEmail fetches an active or inactive user by email.
func (s *Store) GetUserByEmail(ctx context.Context, email string) (*domain.User, error) {
	const q = `
		SELECT id, email, full_name, password_hash, role, is_active, created_at, updated_at
		FROM users
		WHERE email = $1`

	var u domain.User
	var role string
	err := s.pool.QueryRow(ctx, q, email).Scan(
		&u.ID, &u.Email, &u.FullName, &u.PasswordHash, &role, &u.IsActive, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("user not found")
		}
		return nil, fmt.Errorf("get user by email: %w", err)
	}
	u.Role = domain.Role(role)
	return &u, nil
}

// GetUserByID fetches a user by ID.
func (s *Store) GetUserByID(ctx context.Context, id string) (*domain.User, error) {
	const q = `
		SELECT id, email, full_name, password_hash, role, is_active, created_at, updated_at
		FROM users
		WHERE id = $1`

	var u domain.User
	var role string
	err := s.pool.QueryRow(ctx, q, id).Scan(
		&u.ID, &u.Email, &u.FullName, &u.PasswordHash, &role, &u.IsActive, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("user not found")
		}
		return nil, fmt.Errorf("get user by id: %w", err)
	}
	u.Role = domain.Role(role)
	return &u, nil
}

// CreateInquiryWithOutbox atomically persists an inquiry, links verified attachments,
// writes an audit log, and enqueues an outbox event inside a single ACID transaction.
func (s *Store) CreateInquiryWithOutbox(
	ctx context.Context,
	inq *domain.Inquiry,
	attachmentIDs []string,
	eventType string,
	ipAddress string,
	userAgent string,
) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	meta := inq.Metadata
	if len(meta) == 0 {
		meta = json.RawMessage(`{}`)
	}

	var idempKey any
	if inq.IdempotencyKey != "" {
		idempKey = inq.IdempotencyKey
	}

	const insertInquiry = `
		INSERT INTO inquiries (
			inquiry_type, full_name, email, company, role_title, budget_tier, message, status, idempotency_key, metadata
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id, created_at, updated_at`

	err = tx.QueryRow(ctx, insertInquiry,
		string(inq.InquiryType), inq.FullName, inq.Email, inq.Company,
		inq.RoleTitle, inq.BudgetTier, inq.Message, string(inq.Status), idempKey, meta,
	).Scan(&inq.ID, &inq.CreatedAt, &inq.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return domain.NewConflictError("duplicate inquiry idempotency key")
		}
		return fmt.Errorf("insert inquiry: %w", err)
	}

	if len(attachmentIDs) > 0 {
		const linkAttachments = `
			UPDATE attachments
			SET inquiry_id = $1, status = 'verified'
			WHERE id::text = ANY($2) AND status = 'pending'`
		if _, err := tx.Exec(ctx, linkAttachments, inq.ID, attachmentIDs); err != nil {
			return fmt.Errorf("link attachments: %w", err)
		}
	}

	payloadBytes, err := json.Marshal(inq)
	if err != nil {
		return fmt.Errorf("marshal outbox payload: %w", err)
	}

	const insertOutbox = `
		INSERT INTO outbox_events (aggregate_type, aggregate_id, event_type, payload)
		VALUES ($1, $2, $3, $4)`
	if _, err := tx.Exec(ctx, insertOutbox, "inquiry", inq.ID, eventType, payloadBytes); err != nil {
		return fmt.Errorf("insert outbox event: %w", err)
	}

	const insertAudit = `
		INSERT INTO audit_logs (action, resource_type, resource_id, ip_address, user_agent, changes)
		VALUES ($1, $2, $3, $4, $5, $6)`
	if _, err := tx.Exec(ctx, insertAudit, "inquiry.created", "inquiry", inq.ID, ipAddress, userAgent, payloadBytes); err != nil {
		return fmt.Errorf("insert audit log: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit inquiry tx: %w", err)
	}
	return nil
}

// GetInquiryByID returns a single inquiry along with its linked attachments.
func (s *Store) GetInquiryByID(ctx context.Context, id string) (*domain.InquiryWithAttachments, error) {
	const q = `
		SELECT id, inquiry_type, full_name, email, company, role_title, budget_tier, message, status, assigned_to, COALESCE(idempotency_key, ''), metadata, created_at, updated_at
		FROM inquiries
		WHERE id = $1`

	var res domain.InquiryWithAttachments
	var iType, iStatus string
	err := s.pool.QueryRow(ctx, q, id).Scan(
		&res.ID, &iType, &res.FullName, &res.Email, &res.Company,
		&res.RoleTitle, &res.BudgetTier, &res.Message, &iStatus,
		&res.AssignedTo, &res.IdempotencyKey, &res.Metadata, &res.CreatedAt, &res.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("inquiry not found")
		}
		return nil, fmt.Errorf("get inquiry: %w", err)
	}
	res.InquiryType = domain.InquiryType(iType)
	res.Status = domain.InquiryStatus(iStatus)

	const attQ = `
		SELECT id, inquiry_id, s3_key, filename, content_type, size_bytes, status, created_at
		FROM attachments
		WHERE inquiry_id = $1 AND status != 'deleted'
		ORDER BY created_at ASC`
	rows, err := s.pool.Query(ctx, attQ, id)
	if err != nil {
		return nil, fmt.Errorf("list inquiry attachments: %w", err)
	}
	defer rows.Close()

	res.Attachments = make([]domain.Attachment, 0)
	for rows.Next() {
		var a domain.Attachment
		var aStatus string
		if err := rows.Scan(&a.ID, &a.InquiryID, &a.S3Key, &a.Filename, &a.ContentType, &a.SizeBytes, &aStatus, &a.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan attachment: %w", err)
		}
		a.Status = domain.AttachmentStatus(aStatus)
		res.Attachments = append(res.Attachments, a)
	}
	return &res, rows.Err()
}

// ListInquiries returns paginated inquiries filtered optionally by status or inquiry_type.
func (s *Store) ListInquiries(ctx context.Context, status, inquiryType string, limit, offset int) ([]domain.Inquiry, error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	if offset < 0 {
		offset = 0
	}

	const q = `
		SELECT id, inquiry_type, full_name, email, company, role_title, budget_tier, message, status, COALESCE(idempotency_key, ''), metadata, created_at, updated_at
		FROM inquiries
		WHERE ($1 = '' OR status = $1)
		  AND ($2 = '' OR inquiry_type = $2)
		ORDER BY created_at DESC
		LIMIT $3 OFFSET $4`

	rows, err := s.pool.Query(ctx, q, status, inquiryType, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list inquiries: %w", err)
	}
	defer rows.Close()

	out := make([]domain.Inquiry, 0)
	for rows.Next() {
		var inq domain.Inquiry
		var iType, iStatus string
		if err := rows.Scan(
			&inq.ID, &iType, &inq.FullName, &inq.Email, &inq.Company,
			&inq.RoleTitle, &inq.BudgetTier, &inq.Message, &iStatus,
			&inq.IdempotencyKey, &inq.Metadata, &inq.CreatedAt, &inq.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan inquiry: %w", err)
		}
		inq.InquiryType = domain.InquiryType(iType)
		inq.Status = domain.InquiryStatus(iStatus)
		out = append(out, inq)
	}
	return out, rows.Err()
}

// UpdateInquiryStatus updates an inquiry's status and records an audit log entry.
func (s *Store) UpdateInquiryStatus(ctx context.Context, id string, status domain.InquiryStatus, actorID, ipAddress, userAgent string) (*domain.Inquiry, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const q = `
		UPDATE inquiries
		SET status = $2, updated_at = NOW()
		WHERE id = $1
		RETURNING id, inquiry_type, full_name, email, company, role_title, budget_tier, message, status, COALESCE(idempotency_key, ''), metadata, created_at, updated_at`

	var inq domain.Inquiry
	var iType, iStatus string
	err = tx.QueryRow(ctx, q, id, string(status)).Scan(
		&inq.ID, &iType, &inq.FullName, &inq.Email, &inq.Company,
		&inq.RoleTitle, &inq.BudgetTier, &inq.Message, &iStatus,
		&inq.IdempotencyKey, &inq.Metadata, &inq.CreatedAt, &inq.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("inquiry not found")
		}
		return nil, fmt.Errorf("update inquiry status: %w", err)
	}
	inq.InquiryType = domain.InquiryType(iType)
	inq.Status = domain.InquiryStatus(iStatus)

	var actorPtr *string
	if actorID != "" {
		actorPtr = &actorID
	}
	changes, _ := json.Marshal(map[string]string{"status": string(status)})
	const insertAudit = `
		INSERT INTO audit_logs (actor_id, action, resource_type, resource_id, ip_address, user_agent, changes)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`
	if _, err := tx.Exec(ctx, insertAudit, actorPtr, "inquiry.status_updated", "inquiry", inq.ID, ipAddress, userAgent, changes); err != nil {
		return nil, fmt.Errorf("insert audit log: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit update inquiry tx: %w", err)
	}
	return &inq, nil
}

// ListPublishedServices returns published services ordered by sort_order.
func (s *Store) ListPublishedServices(ctx context.Context) ([]domain.Service, error) {
	const q = `
		SELECT id, slug, title, summary, deliverables, is_published, sort_order, created_at, updated_at
		FROM services
		WHERE is_published = TRUE
		ORDER BY sort_order ASC, created_at ASC`

	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list services: %w", err)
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

// CreateAttachment records a pending S3 upload attachment.
func (s *Store) CreateAttachment(ctx context.Context, att *domain.Attachment) error {
	const q = `
		INSERT INTO attachments (inquiry_id, s3_key, filename, content_type, size_bytes, status)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, created_at`

	err := s.pool.QueryRow(ctx, q, att.InquiryID, att.S3Key, att.Filename, att.ContentType, att.SizeBytes, string(att.Status)).
		Scan(&att.ID, &att.CreatedAt)
	if err != nil {
		return fmt.Errorf("insert attachment: %w", err)
	}
	return nil
}

// ClaimPendingOutboxEvents locks up to limit pending outbox events for relay processing.
func (s *Store) ClaimPendingOutboxEvents(ctx context.Context, limit int) ([]domain.OutboxEvent, error) {
	if limit <= 0 {
		limit = 20
	}

	const q = `
		WITH claimed AS (
			SELECT id
			FROM outbox_events
			WHERE status = 'pending' AND next_retry_at <= NOW()
			ORDER BY created_at ASC
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		UPDATE outbox_events o
		SET next_retry_at = NOW() + INTERVAL '60 seconds'
		FROM claimed
		WHERE o.id = claimed.id
		RETURNING o.id, o.aggregate_type, o.aggregate_id, o.event_type, o.payload, o.status, o.attempts, o.next_retry_at, o.created_at`

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("begin outbox tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, q, limit)
	if err != nil {
		return nil, fmt.Errorf("query outbox events: %w", err)
	}

	events := make([]domain.OutboxEvent, 0)
	for rows.Next() {
		var ev domain.OutboxEvent
		var status string
		if err := rows.Scan(
			&ev.ID, &ev.AggregateType, &ev.AggregateID, &ev.EventType,
			&ev.Payload, &status, &ev.Attempts, &ev.NextRetryAt, &ev.CreatedAt,
		); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan outbox event: %w", err)
		}
		ev.Status = domain.OutboxStatus(status)
		events = append(events, ev)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit outbox claim: %w", err)
	}
	return events, nil
}

// MarkOutboxProcessed marks an outbox event as processed.
func (s *Store) MarkOutboxProcessed(ctx context.Context, id string) error {
	const q = `UPDATE outbox_events SET status = 'processed' WHERE id = $1`
	_, err := s.pool.Exec(ctx, q, id)
	return err
}

// MarkOutboxRetry increments attempts and schedules exponential backoff or marks failed.
func (s *Store) MarkOutboxRetry(ctx context.Context, id string, attempts int) error {
	if attempts >= 5 {
		const failQ = `UPDATE outbox_events SET status = 'failed', attempts = $2 WHERE id = $1`
		_, err := s.pool.Exec(ctx, failQ, id, attempts)
		return err
	}
	backoff := time.Duration(1<<attempts) * 5 * time.Second
	nextRetry := time.Now().UTC().Add(backoff)
	const retryQ = `UPDATE outbox_events SET attempts = $2, next_retry_at = $3 WHERE id = $1`
	_, err := s.pool.Exec(ctx, retryQ, id, attempts, nextRetry)
	return err
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
