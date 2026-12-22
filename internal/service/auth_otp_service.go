package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"math/big"
	"net/mail"
	"strings"
	"time"

	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/0906TechConsult/backend/internal/infrastructure/mailer"
	"github.com/0906TechConsult/backend/internal/security"
)

const (
	otpPurposeVerifyEmail   = "verify_email"
	otpPurposeResetPassword = "reset_password"
	otpTTL                  = 10 * time.Minute
	otpMaxAttempts          = 5
)

// SuperAdminSetupStatus reports whether initial Super Admin bootstrapping is open.
type SuperAdminSetupStatus struct {
	NeedsSetup       bool `json:"needs_setup"`
	SetupKeyRequired bool `json:"setup_key_required"`
}

// BootstrapSuperAdminInput holds validated fields for creating the initial Super Admin.
type BootstrapSuperAdminInput struct {
	FullName string `json:"full_name"`
	Email    string `json:"email"`
	Password string `json:"password"`
	SetupKey string `json:"setup_key"`
}

// GetSuperAdminSetupStatus checks whether any super_admin account exists yet.
func (s *AppService) GetSuperAdminSetupStatus(ctx context.Context) (*SuperAdminSetupStatus, error) {
	count, err := s.store.CountUsersByRole(ctx, domain.RoleSuperAdmin)
	if err != nil {
		return nil, err
	}
	return &SuperAdminSetupStatus{
		NeedsSetup:       count == 0,
		SetupKeyRequired: strings.TrimSpace(s.cfg.Bootstrap.SuperAdminSetupKey) != "",
	}, nil
}

// BootstrapSuperAdmin creates the first Super Admin account when none exists yet,
// sends a welcome/verification email, and issues a live TokenPair.
func (s *AppService) BootstrapSuperAdmin(ctx context.Context, in BootstrapSuperAdminInput) (*TokenPair, error) {
	status, err := s.GetSuperAdminSetupStatus(ctx)
	if err != nil {
		return nil, err
	}
	if !status.NeedsSetup {
		return nil, domain.NewForbiddenError("super admin account has already been initialized")
	}

	expectedKey := strings.TrimSpace(s.cfg.Bootstrap.SuperAdminSetupKey)
	if expectedKey != "" && strings.TrimSpace(in.SetupKey) != expectedKey {
		return nil, domain.NewForbiddenError("invalid super admin setup key")
	}

	in.FullName = strings.TrimSpace(in.FullName)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	fields := make(map[string]string)
	if len(in.FullName) < 2 || len(in.FullName) > 120 {
		fields["full_name"] = "must be between 2 and 120 characters"
	}
	if _, err := mail.ParseAddress(in.Email); err != nil {
		fields["email"] = "must be a valid email address"
	}
	if len(in.Password) < 10 {
		fields["password"] = "must be at least 10 characters"
	}
	if len(fields) > 0 {
		return nil, domain.NewValidationError("invalid super admin setup fields", fields)
	}

	hash, err := security.HashPassword(in.Password)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	u := &domain.User{
		Email:        in.Email,
		FullName:     in.FullName,
		PasswordHash: hash,
		Role:         domain.RoleSuperAdmin,
		IsActive:     true,
	}
	if err := s.store.CreateUser(ctx, u); err != nil {
		return nil, err
	}
	_ = s.store.MarkUserEmailVerified(ctx, u.Email)

	_ = s.sendTransactionalEmail(
		ctx,
		u.Email,
		"0906 Technologies — Super Admin Account Initialized",
		renderBrandedEmail(
			"Super Admin Initialized",
			fmt.Sprintf("Hello %s,", html.EscapeString(u.FullName)),
			"Your Super Admin governance account for the 0906 Technologies CRM & Portal is now active. You have full authority to provision Admin accounts, approve staff registrations, and review security audit logs.",
			"",
		),
	)

	return s.Login(ctx, u.Email, in.Password)
}

// SendVerificationOTP generates a 6-digit email verification OTP and sends it via SMTP.
func (s *AppService) SendVerificationOTP(ctx context.Context, email, fullName string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if _, err := mail.ParseAddress(email); err != nil {
		return domain.NewValidationError("valid email is required", nil)
	}
	code, codeHash, err := generateNumericOTP(6)
	if err != nil {
		return err
	}
	if err := s.store.CreateAuthOTP(ctx, email, otpPurposeVerifyEmail, codeHash, time.Now().Add(otpTTL)); err != nil {
		return err
	}
	greeting := "Hello,"
	if strings.TrimSpace(fullName) != "" {
		greeting = fmt.Sprintf("Hello %s,", html.EscapeString(strings.TrimSpace(fullName)))
	}
	return s.sendTransactionalEmail(
		ctx,
		email,
		"0906 Technologies — Verify Your Account Email",
		renderBrandedEmail(
			"Verify Your Email",
			greeting,
			"Use the 6-digit verification code below to confirm your email address for the 0906 Technologies Portal. This code expires in 10 minutes.",
			code,
		),
	)
}

// VerifyEmailWithOTP verifies a 6-digit OTP and marks the user's email as verified.
func (s *AppService) VerifyEmailWithOTP(ctx context.Context, email, code string) error {
	if err := s.verifyAndConsumeOTP(ctx, email, otpPurposeVerifyEmail, code); err != nil {
		return err
	}
	return s.store.MarkUserEmailVerified(ctx, strings.ToLower(strings.TrimSpace(email)))
}

// RequestPasswordResetOTP sends a 6-digit password reset OTP if the account exists.
// Always returns nil for unknown emails to prevent account enumeration.
func (s *AppService) RequestPasswordResetOTP(ctx context.Context, email string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if _, err := mail.ParseAddress(email); err != nil {
		return domain.NewValidationError("please enter a valid email address", nil)
	}

	u, err := s.store.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		return err
	}

	code, codeHash, err := generateNumericOTP(6)
	if err != nil {
		return err
	}
	if err := s.store.CreateAuthOTP(ctx, u.Email, otpPurposeResetPassword, codeHash, time.Now().Add(otpTTL)); err != nil {
		return err
	}

	return s.sendTransactionalEmail(
		ctx,
		u.Email,
		"0906 Technologies — Password Reset Code",
		renderBrandedEmail(
			"Password Reset Request",
			fmt.Sprintf("Hello %s,", html.EscapeString(u.FullName)),
			"We received a request to reset your 0906 Technologies Portal password. Enter the 6-digit code below to set a new password. This code expires in 10 minutes.",
			code,
		),
	)
}

// ResetPasswordWithOTP verifies the 6-digit OTP and updates the account's password hash.
func (s *AppService) ResetPasswordWithOTP(ctx context.Context, email, code, newPassword string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if len(newPassword) < 10 {
		return domain.NewValidationError("new password must be at least 10 characters", map[string]string{
			"new_password": "must be at least 10 characters",
		})
	}
	if err := s.verifyAndConsumeOTP(ctx, email, otpPurposeResetPassword, code); err != nil {
		return err
	}
	hash, err := security.HashPassword(newPassword)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	if err := s.store.UpdateUserPasswordHash(ctx, email, hash); err != nil {
		return err
	}
	_ = s.store.MarkUserEmailVerified(ctx, email)
	return nil
}

func (s *AppService) verifyAndConsumeOTP(ctx context.Context, email, purpose, code string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	cleanCode := strings.TrimSpace(code)
	if len(cleanCode) != 6 {
		return domain.NewValidationError("please enter the 6-digit verification code", nil)
	}

	otp, err := s.store.GetLatestActiveAuthOTP(ctx, email, purpose)
	if err != nil {
		return domain.NewValidationError("invalid or expired verification code", nil)
	}
	if otp.Attempts >= otpMaxAttempts {
		_ = s.store.ConsumeAuthOTP(ctx, otp.ID)
		return domain.NewValidationError("too many failed attempts; please request a new code", nil)
	}

	if hashOTPCode(cleanCode) != otp.CodeHash {
		_ = s.store.IncrementOTPAttempts(ctx, otp.ID)
		return domain.NewValidationError("invalid verification code", nil)
	}

	return s.store.ConsumeAuthOTP(ctx, otp.ID)
}

func (s *AppService) sendTransactionalEmail(ctx context.Context, to, subject, htmlBody string) error {
	if strings.TrimSpace(s.cfg.Email.SMTPHost) == "" {
		return nil
	}
	m := mailer.NewSMTPMailer(s.cfg.Email)
	return m.Send(ctx, mailer.Message{
		To:      to,
		Subject: subject,
		HTML:    htmlBody,
	})
}

func generateNumericOTP(digits int) (rawCode string, codeHash string, err error) {
	const charset = "0123456789"
	var b strings.Builder
	ten := big.NewInt(10)
	for i := 0; i < digits; i++ {
		n, err := rand.Int(rand.Reader, ten)
		if err != nil {
			return "", "", fmt.Errorf("generate otp: %w", err)
		}
		b.WriteByte(charset[n.Int64()])
	}
	raw := b.String()
	return raw, hashOTPCode(raw), nil
}

func hashOTPCode(code string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(code)))
	return hex.EncodeToString(sum[:])
}

func renderBrandedEmail(title, greeting, bodyText, otpCode string) string {
	otpBlock := ""
	if otpCode != "" {
		otpBlock = fmt.Sprintf(
			`<div style="margin:24px 0;padding:18px;border-radius:12px;background:#f4f6f9;border:1px solid #e2e8f0;text-align:center;">
				<span style="font-family:monospace;font-size:28px;font-weight:700;letter-spacing:8px;color:#0f172a;">%s</span>
			</div>`,
			html.EscapeString(otpCode),
		)
	}
	return fmt.Sprintf(`<!DOCTYPE html>
<html><body style="margin:0;padding:32px 16px;background:#f8fafc;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',sans-serif;color:#0f172a;">
<div style="max-width:520px;margin:0 auto;background:#ffffff;border:1px solid #e2e8f0;border-radius:16px;padding:32px;">
  <p style="margin:0 0 8px;font-family:monospace;font-size:11px;letter-spacing:2px;color:#2563eb;text-transform:uppercase;">0906 TECHNOLOGIES</p>
  <h1 style="margin:0 0 16px;font-size:22px;font-weight:600;color:#0f172a;">%s</h1>
  <p style="margin:0 0 12px;font-size:15px;line-height:1.6;color:#334155;">%s</p>
  <p style="margin:0 0 16px;font-size:15px;line-height:1.6;color:#334155;">%s</p>
  %s
  <p style="margin:24px 0 0;font-size:12px;color:#64748b;border-top:1px solid #e2e8f0;padding-top:16px;">If you did not initiate this request, you can safely ignore this email.</p>
</div>
</body></html>`,
		html.EscapeString(title),
		greeting,
		html.EscapeString(bodyText),
		otpBlock,
	)
}
