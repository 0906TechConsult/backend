package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/jackc/pgx/v5"
)

// ClientTestimonial stores verified client feedback awaiting or granted approval.
type ClientTestimonial struct {
	ID        string    `json:"id"`
	Token     string    `json:"token,omitempty"`
	Name      string    `json:"name"`
	Company   string    `json:"company"`
	Industry  string    `json:"industry"`
	Rating    int       `json:"rating"`
	Quote     string    `json:"quote"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (s *Store) CreateTestimonial(ctx context.Context, t *ClientTestimonial) error {
	if t.Industry == "" {
		t.Industry = "General"
	}
	const q = `
		INSERT INTO client_testimonials (token, name, company, industry, rating, quote, status)
		VALUES ($1, $2, $3, $4, $5, $6, 'pending')
		RETURNING id, status, created_at, updated_at`
	return s.pool.QueryRow(ctx, q, t.Token, t.Name, t.Company, t.Industry, t.Rating, t.Quote).
		Scan(&t.ID, &t.Status, &t.CreatedAt, &t.UpdatedAt)
}

func (s *Store) ListTestimonials(ctx context.Context, status string, limit int) ([]ClientTestimonial, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	const q = `
		SELECT id, token, name, company, industry, rating, quote, status, created_at, updated_at
		FROM client_testimonials
		WHERE ($1 = '' OR status = $1)
		ORDER BY created_at DESC
		LIMIT $2`
	rows, err := s.pool.Query(ctx, q, status, limit)
	if err != nil {
		return nil, fmt.Errorf("list testimonials: %w", err)
	}
	defer rows.Close()

	out := make([]ClientTestimonial, 0)
	for rows.Next() {
		var t ClientTestimonial
		if err := rows.Scan(&t.ID, &t.Token, &t.Name, &t.Company, &t.Industry, &t.Rating, &t.Quote, &t.Status, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan testimonial: %w", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) UpdateTestimonialStatus(ctx context.Context, id, status string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE client_testimonials
		SET status = $2, updated_at = NOW()
		WHERE id = $1`, id, status)
	if err != nil {
		return fmt.Errorf("update testimonial status: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.NewNotFoundError("testimonial not found")
	}
	return nil
}

func _() { _ = errors.Is; _ = pgx.ErrNoRows }
