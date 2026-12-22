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

// ApprovalRequest represents a governance action waiting for CEO / MD sign-off.
type ApprovalRequest struct {
	ID          string          `json:"id"`
	ActionType  string          `json:"action_type"`
	TargetType  string          `json:"target_type"`
	TargetID    string          `json:"target_id"`
	Title       string          `json:"title"`
	Payload     json.RawMessage `json:"payload"`
	Status      string          `json:"status"`
	RequestedBy *string         `json:"requested_by,omitempty"`
	ReqName     string          `json:"requested_by_name,omitempty"`
	ReviewedBy  *string         `json:"reviewed_by,omitempty"`
	ReviewNote  string          `json:"review_note,omitempty"`
	ReviewedAt  *time.Time      `json:"reviewed_at,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

// CreateApprovalRequest inserts a new governance approval request.
func (s *Store) CreateApprovalRequest(ctx context.Context, req *ApprovalRequest) error {
	if len(req.Payload) == 0 {
		req.Payload = json.RawMessage(`{}`)
	}
	const q = `
		INSERT INTO approval_requests (action_type, target_type, target_id, title, payload, requested_by)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, status, created_at, updated_at`
	return s.pool.QueryRow(ctx, q, req.ActionType, req.TargetType, req.TargetID, req.Title, req.Payload, req.RequestedBy).
		Scan(&req.ID, &req.Status, &req.CreatedAt, &req.UpdatedAt)
}

// ListApprovalRequests returns governance approval requests filtered optionally by status.
func (s *Store) ListApprovalRequests(ctx context.Context, status string, limit int) ([]ApprovalRequest, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	const q = `
		SELECT a.id, a.action_type, a.target_type, a.target_id, a.title, a.payload, a.status,
		       a.requested_by, COALESCE(u.full_name, ''), a.reviewed_by, a.review_note, a.reviewed_at,
		       a.created_at, a.updated_at
		FROM approval_requests a
		LEFT JOIN users u ON u.id = a.requested_by
		WHERE ($1 = '' OR a.status = $1)
		ORDER BY a.created_at DESC
		LIMIT $2`
	rows, err := s.pool.Query(ctx, q, status, limit)
	if err != nil {
		return nil, fmt.Errorf("list approval requests: %w", err)
	}
	defer rows.Close()

	out := make([]ApprovalRequest, 0)
	for rows.Next() {
		var a ApprovalRequest
		if err := rows.Scan(
			&a.ID, &a.ActionType, &a.TargetType, &a.TargetID, &a.Title, &a.Payload, &a.Status,
			&a.RequestedBy, &a.ReqName, &a.ReviewedBy, &a.ReviewNote, &a.ReviewedAt,
			&a.CreatedAt, &a.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan approval request: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ReviewApprovalRequest records a super_admin decision on a pending approval request.
func (s *Store) ReviewApprovalRequest(ctx context.Context, id, reviewerID, decision, note string) (*ApprovalRequest, error) {
	const q = `
		UPDATE approval_requests
		SET status = $2, reviewed_by = $3, review_note = $4, reviewed_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND status = 'pending'
		RETURNING id, action_type, target_type, target_id, title, payload, status, requested_by, reviewed_by, review_note, reviewed_at, created_at, updated_at`
	var a ApprovalRequest
	err := s.pool.QueryRow(ctx, q, id, decision, reviewerID, note).Scan(
		&a.ID, &a.ActionType, &a.TargetType, &a.TargetID, &a.Title, &a.Payload, &a.Status,
		&a.RequestedBy, &a.ReviewedBy, &a.ReviewNote, &a.ReviewedAt, &a.CreatedAt, &a.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("pending approval request not found")
		}
		return nil, fmt.Errorf("review approval request: %w", err)
	}
	return &a, nil
}
