package postgres

import (
	"context"
	"encoding/json"
	"fmt"
)

// UserMFAState holds a user's persisted 2FA/MFA configuration.
type UserMFAState struct {
	Enabled        bool
	SecretEnc      string
	RecoveryHashes []string
}

// GetUserMFA fetches a user's MFA enrollment state and encrypted secret.
func (s *Store) GetUserMFA(ctx context.Context, userID string) (*UserMFAState, error) {
	const q = `SELECT mfa_enabled, mfa_secret_enc, mfa_recovery_hashes FROM users WHERE id = $1`
	var st UserMFAState
	var raw json.RawMessage
	if err := s.pool.QueryRow(ctx, q, userID).Scan(&st.Enabled, &st.SecretEnc, &raw); err != nil {
		return nil, fmt.Errorf("get user mfa: %w", err)
	}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &st.RecoveryHashes)
	}
	return &st, nil
}

// EnableUserMFA activates TOTP MFA for a user with an encrypted secret and recovery hashes.
func (s *Store) EnableUserMFA(ctx context.Context, userID, secretEnc string, recoveryHashes []string) error {
	raw, _ := json.Marshal(recoveryHashes)
	const q = `
		UPDATE users
		SET mfa_enabled = TRUE, mfa_secret_enc = $2, mfa_recovery_hashes = $3, mfa_enrolled_at = NOW()
		WHERE id = $1`
	if _, err := s.pool.Exec(ctx, q, userID, secretEnc, raw); err != nil {
		return fmt.Errorf("enable user mfa: %w", err)
	}
	return nil
}

// DisableUserMFA deactivates TOTP MFA and clears stored secrets for a user.
func (s *Store) DisableUserMFA(ctx context.Context, userID string) error {
	const q = `
		UPDATE users
		SET mfa_enabled = FALSE, mfa_secret_enc = '', mfa_recovery_hashes = '[]'::jsonb, mfa_enrolled_at = NULL
		WHERE id = $1`
	if _, err := s.pool.Exec(ctx, q, userID); err != nil {
		return fmt.Errorf("disable user mfa: %w", err)
	}
	return nil
}

// UpdateUserRecoveryHashes replaces the remaining hashed recovery codes for a user.
func (s *Store) UpdateUserRecoveryHashes(ctx context.Context, userID string, hashes []string) error {
	raw, _ := json.Marshal(hashes)
	_, err := s.pool.Exec(ctx, `UPDATE users SET mfa_recovery_hashes = $2 WHERE id = $1`, userID, raw)
	return err
}
