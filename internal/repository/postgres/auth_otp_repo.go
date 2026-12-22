package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// AuthOTP represents a persisted single-use 6-digit OTP verification record.
type AuthOTP struct {
	ID         uuid.UUID
	Email      string
	Purpose    string
	CodeHash   string
	Attempts   int
	ExpiresAt  time.Time
	ConsumedAt *time.Time
	CreatedAt  time.Time
}

// CountUsersByRole returns the number of users holding the given role.
func (s *Store) CountUsersByRole(ctx context.Context, role domain.Role) (int, error) {
	const q = `SELECT COUNT(*)::int FROM users WHERE role = $1`
	var count int
	if err := s.pool.QueryRow(ctx, q, string(role)).Scan(&count); err != nil {
		return 0, fmt.Errorf("count users by role: %w", err)
	}
	return count, nil
}

// UpdateUserPasswordHash updates a user's password hash by email.
func (s *Store) UpdateUserPasswordHash(ctx context.Context, email, passwordHash string) error {
	const q = `
		UPDATE users
		SET password_hash = $2, updated_at = NOW()
		WHERE LOWER(email) = LOWER($1)`
	ct, err := s.pool.Exec(ctx, q, email, passwordHash)
	if err != nil {
		return fmt.Errorf("update user password: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return domain.NewNotFoundError("account not found")
	}
	return nil
}

// MarkUserEmailVerified records email verification timestamp for a user.
func (s *Store) MarkUserEmailVerified(ctx context.Context, email string) error {
	const q = `
		UPDATE users
		SET email_verified_at = COALESCE(email_verified_at, NOW()), updated_at = NOW()
		WHERE LOWER(email) = LOWER($1)`
	if _, err := s.pool.Exec(ctx, q, email); err != nil {
		return fmt.Errorf("mark email verified: %w", err)
	}
	return nil
}

// CreateAuthOTP invalidates prior unconsumed OTPs for the same email+purpose and inserts a fresh one.
func (s *Store) CreateAuthOTP(ctx context.Context, email, purpose, codeHash string, expiresAt time.Time) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin create otp tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const expireOld = `
		UPDATE auth_otps
		SET consumed_at = NOW()
		WHERE LOWER(email) = LOWER($1) AND purpose = $2 AND consumed_at IS NULL`
	if _, err := tx.Exec(ctx, expireOld, email, purpose); err != nil {
		return fmt.Errorf("expire old otps: %w", err)
	}

	const insertQ = `
		INSERT INTO auth_otps (email, purpose, code_hash, expires_at)
		VALUES (LOWER($1), $2, $3, $4)`
	if _, err := tx.Exec(ctx, insertQ, email, purpose, codeHash, expiresAt); err != nil {
		return fmt.Errorf("insert otp: %w", err)
	}

	return tx.Commit(ctx)
}

// GetLatestActiveAuthOTP fetches the most recent unconsumed, unexpired OTP for email+purpose.
func (s *Store) GetLatestActiveAuthOTP(ctx context.Context, email, purpose string) (*AuthOTP, error) {
	const q = `
		SELECT id, email, purpose, code_hash, attempts, expires_at, consumed_at, created_at
		FROM auth_otps
		WHERE LOWER(email) = LOWER($1)
		  AND purpose = $2
		  AND consumed_at IS NULL
		  AND expires_at > NOW()
		ORDER BY created_at DESC
		LIMIT 1`

	var otp AuthOTP
	err := s.pool.QueryRow(ctx, q, email, purpose).Scan(
		&otp.ID,
		&otp.Email,
		&otp.Purpose,
		&otp.CodeHash,
		&otp.Attempts,
		&otp.ExpiresAt,
		&otp.ConsumedAt,
		&otp.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("no active verification code found or code expired")
		}
		return nil, fmt.Errorf("get active otp: %w", err)
	}
	return &otp, nil
}

// IncrementOTPAttempts increments failed verification attempt count.
func (s *Store) IncrementOTPAttempts(ctx context.Context, id uuid.UUID) error {
	const q = `UPDATE auth_otps SET attempts = attempts + 1 WHERE id = $1`
	_, err := s.pool.Exec(ctx, q, id)
	return err
}

// ConsumeAuthOTP marks an OTP as consumed so it cannot be reused.
func (s *Store) ConsumeAuthOTP(ctx context.Context, id uuid.UUID) error {
	const q = `UPDATE auth_otps SET consumed_at = NOW() WHERE id = $1`
	_, err := s.pool.Exec(ctx, q, id)
	return err
}
