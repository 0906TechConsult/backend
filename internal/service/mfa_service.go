package service

import (
	"context"
	"strings"
	"time"

	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/0906TechConsult/backend/internal/security"
)

// MFAEnrollResult holds the TOTP secret and otpauth URI returned during MFA enrollment.
type MFAEnrollResult struct {
	Secret     string `json:"secret"`
	OTPAuthURI string `json:"otpauth_uri"`
}

// GetMFAStatus returns whether TOTP MFA is enabled for the user.
func (s *AppService) GetMFAStatus(ctx context.Context, userID string) (bool, error) {
	st, err := s.store.GetUserMFA(ctx, userID)
	if err != nil {
		return false, err
	}
	return st.Enabled, nil
}

// EnrollMFA generates a new TOTP secret and otpauth provisioning URI for a user.
func (s *AppService) EnrollMFA(_ context.Context, _, email string) (*MFAEnrollResult, error) {
	secret, err := security.GenerateTOTPSecret()
	if err != nil {
		return nil, err
	}
	issuer := "0906 Technologies"
	return &MFAEnrollResult{
		Secret:     secret,
		OTPAuthURI: security.BuildOTPAuthURI(issuer, email, secret),
	}, nil
}

// ConfirmMFA verifies the initial TOTP code, enables MFA, and returns one-time recovery codes.
func (s *AppService) ConfirmMFA(ctx context.Context, userID, secret, code string) ([]string, error) {
	if !security.VerifyTOTP(secret, code, time.Now().UTC()) {
		return nil, domain.NewValidationError("invalid 6-digit authenticator code", nil)
	}
	enc, err := security.EncryptSecret(s.cfg.Security.JWTSecret, secret)
	if err != nil {
		return nil, err
	}
	plain, hashes, err := security.GenerateRecoveryCodes(8)
	if err != nil {
		return nil, err
	}
	if err := s.store.EnableUserMFA(ctx, userID, enc, hashes); err != nil {
		return nil, err
	}
	return plain, nil
}

// DisableMFA verifies a valid TOTP or recovery code and disables MFA for the user.
func (s *AppService) DisableMFA(ctx context.Context, userID, code string) error {
	st, err := s.store.GetUserMFA(ctx, userID)
	if err != nil {
		return err
	}
	if !st.Enabled {
		return nil
	}
	secret, err := security.DecryptSecret(s.cfg.Security.JWTSecret, st.SecretEnc)
	if err != nil {
		return err
	}
	if !security.VerifyTOTP(secret, strings.TrimSpace(code), time.Now().UTC()) {
		return domain.NewValidationError("invalid 6-digit authenticator code", nil)
	}
	return s.store.DisableUserMFA(ctx, userID)
}

// VerifyUserMFACode validates either a 6-digit TOTP code or a single-use recovery code.
func (s *AppService) VerifyUserMFACode(ctx context.Context, userID, code string) (bool, error) {
	st, err := s.store.GetUserMFA(ctx, userID)
	if err != nil {
		return false, err
	}
	if !st.Enabled {
		return true, nil
	}
	clean := strings.TrimSpace(code)
	if clean == "" {
		return false, nil
	}
	secret, err := security.DecryptSecret(s.cfg.Security.JWTSecret, st.SecretEnc)
	if err == nil && security.VerifyTOTP(secret, clean, time.Now().UTC()) {
		return true, nil
	}
	// Check single-use recovery codes
	hashed := security.HashToken(strings.ToUpper(clean))
	for i, h := range st.RecoveryHashes {
		if h == hashed {
			remaining := append(st.RecoveryHashes[:i], st.RecoveryHashes[i+1:]...)
			_ = s.store.UpdateUserRecoveryHashes(ctx, userID, remaining)
			return true, nil
		}
	}
	return false, nil
}
