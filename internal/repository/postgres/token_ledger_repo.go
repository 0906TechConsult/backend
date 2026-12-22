package postgres

import (
	"context"
	"fmt"

	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/jackc/pgx/v5"
)

// CreditPlatformTokens atomically credits email tokens to a single managed platform
// and appends an immutable topup transaction row.
func (s *Store) CreditPlatformTokens(ctx context.Context, platformID string, amount int64, reference, actorID string) (int64, error) {
	if amount <= 0 {
		return 0, domain.NewValidationError("token credit amount must be positive", nil)
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return 0, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var balanceAfter int64
	if err := tx.QueryRow(ctx, `
		UPDATE managed_platforms
		SET email_tokens_balance = email_tokens_balance + $2
		WHERE id = $1
		RETURNING email_tokens_balance`, platformID, amount).Scan(&balanceAfter); err != nil {
		return 0, fmt.Errorf("credit platform tokens: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO email_token_transactions (platform_id, tx_type, amount, balance_after, reference, created_by)
		VALUES ($1, 'topup', $2, $3, $4, $5)`, platformID, amount, balanceAfter, reference, actorID); err != nil {
		return 0, fmt.Errorf("insert token topup tx: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit token credit: %w", err)
	}
	return balanceAfter, nil
}

// DeductPlatformTokens atomically debits email tokens from a single managed platform.
// Fails cleanly if the platform does not have sufficient balance.
func (s *Store) DeductPlatformTokens(ctx context.Context, platformID string, amount int64, reference, actorID string) (int64, error) {
	if amount <= 0 {
		return 0, domain.NewValidationError("token deduction amount must be positive", nil)
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return 0, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var balanceAfter int64
	err = tx.QueryRow(ctx, `
		UPDATE managed_platforms
		SET email_tokens_balance = email_tokens_balance - $2,
		    email_tokens_used = email_tokens_used + $2
		WHERE id = $1 AND email_tokens_balance >= $2
		RETURNING email_tokens_balance`, platformID, amount).Scan(&balanceAfter)
	if err != nil {
		return 0, domain.NewValidationError("insufficient email tokens for this platform; top up required", nil)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO email_token_transactions (platform_id, tx_type, amount, balance_after, reference, created_by)
		VALUES ($1, 'deduction', $2, $3, $4, $5)`, platformID, -amount, balanceAfter, reference, actorID); err != nil {
		return 0, fmt.Errorf("insert token deduction tx: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit token deduction: %w", err)
	}
	return balanceAfter, nil
}
