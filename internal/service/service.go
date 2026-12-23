// Package service implements core business workflows, validation, and caching.
package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/0906TechConsult/backend/internal/config"
	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/0906TechConsult/backend/internal/infrastructure/s3"
	"github.com/0906TechConsult/backend/internal/observability"
	"github.com/0906TechConsult/backend/internal/repository/postgres"
	"github.com/0906TechConsult/backend/internal/repository/redis"
	"github.com/0906TechConsult/backend/internal/security"
	"github.com/google/uuid"
)

const servicesCacheKey = "published_services_v1"

// CreateInquiryInput holds validated fields for submitting a public inquiry.
type CreateInquiryInput struct {
	InquiryType    domain.InquiryType `json:"inquiry_type"`
	FullName       string             `json:"full_name"`
	Email          string             `json:"email"`
	Company        string             `json:"company"`
	RoleTitle      string             `json:"role_title"`
	BudgetTier     string             `json:"budget_tier"`
	Message        string             `json:"message"`
	AttachmentIDs  []string           `json:"attachment_ids"`
	IdempotencyKey string             `json:"idempotency_key"`
	Metadata       json.RawMessage    `json:"metadata"`
}

// PresignUploadResult holds the presigned S3 PUT URL and attachment metadata.
type PresignUploadResult struct {
	AttachmentID string    `json:"attachment_id"`
	UploadURL    string    `json:"upload_url"`
	S3Key        string    `json:"s3_key"`
	ExpiresAt    time.Time `json:"expires_at"`
}

// OfferingInput holds validated fields for creating or updating a company service.
type OfferingInput struct {
	Slug         string          `json:"slug"`
	Title        string          `json:"title"`
	Summary      string          `json:"summary"`
	Deliverables json.RawMessage `json:"deliverables"`
	IsPublished  bool            `json:"is_published"`
	SortOrder    int             `json:"sort_order"`
}

// CreateUserInput holds validated fields for creating a portal user account.
type CreateUserInput struct {
	Email    string      `json:"email"`
	FullName string      `json:"full_name"`
	Password string      `json:"password"`
	Role     domain.Role `json:"role"`
}

// RegisterStaffInput holds validated fields for staff self-registration or invite-based sign-up.
type RegisterStaffInput struct {
	FullName   string      `json:"full_name"`
	Email      string      `json:"email"`
	Password   string      `json:"password"`
	Role       domain.Role `json:"role"`
	InviteCode string      `json:"invite_code"`
}

// TokenPair holds issued access/refresh tokens and the authenticated user profile.
type TokenPair struct {
	AccessToken  string       `json:"access_token"`
	RefreshToken string       `json:"refresh_token"`
	ExpiresIn    int64        `json:"expires_in"`
	User         *domain.User `json:"user"`
}

// AppService orchestrates core business workflows across Postgres, Redis, and S3.
type AppService struct {
	store *postgres.Store
	redis *redis.Client
	s3    *s3.Client
	cfg   *config.Config
}

// NewAppService constructs an AppService wired with Postgres, Redis, S3, and config.
func NewAppService(store *postgres.Store, rdb *redis.Client, s3Client *s3.Client, cfg *config.Config) *AppService {
	return &AppService{
		store: store,
		redis: rdb,
		s3:    s3Client,
		cfg:   cfg,
	}
}

// SubmitInquiry validates and atomically persists an investor/founder/client inquiry + outbox event.
func (s *AppService) SubmitInquiry(ctx context.Context, in CreateInquiryInput, ipAddress, userAgent string) (*domain.Inquiry, error) {
	fields := make(map[string]string)

	in.FullName = strings.TrimSpace(in.FullName)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.Message = strings.TrimSpace(in.Message)

	if !in.InquiryType.Valid() {
		fields["inquiry_type"] = "must be one of: investor, founder, enterprise_client, training, general"
	}
	if len(in.FullName) < 2 || len(in.FullName) > 120 {
		fields["full_name"] = "must be between 2 and 120 characters"
	}
	if cleanEmail, errMsg := ValidateStrictEmail(in.Email); errMsg != "" {
		fields["email"] = errMsg
	} else {
		in.Email = cleanEmail
	}
	if len(in.Message) < 10 || len(in.Message) > 5000 {
		fields["message"] = "must be between 10 and 5000 characters"
	}
	if len(fields) > 0 {
		return nil, domain.NewValidationError("invalid inquiry payload", fields)
	}

	for _, attID := range in.AttachmentIDs {
		if _, err := uuid.Parse(attID); err != nil {
			return nil, domain.NewValidationError("invalid attachment_id", map[string]string{"attachment_ids": "must be valid UUIDs"})
		}
		if s.s3 != nil {
			att, err := s.store.GetAttachmentByID(ctx, attID)
			if err != nil {
				return nil, domain.NewValidationError("unknown attachment_id", map[string]string{"attachment_ids": "referenced attachment does not exist"})
			}
			exists, err := s.s3.ObjectExists(ctx, att.S3Key)
			if err != nil || !exists {
				return nil, domain.NewValidationError("attachment not uploaded to storage", map[string]string{"attachment_ids": "upload must complete before submitting inquiry"})
			}
		}
	}

	encryptedMsg, err := security.EncryptAESGCM(s.cfg.Security.EncryptionKey, []byte(in.Message))
	if err != nil {
		return nil, err
	}

	inq := &domain.Inquiry{
		InquiryType:    in.InquiryType,
		FullName:       in.FullName,
		Email:          in.Email,
		Company:        strings.TrimSpace(in.Company),
		RoleTitle:      strings.TrimSpace(in.RoleTitle),
		BudgetTier:     strings.TrimSpace(in.BudgetTier),
		Message:        encryptedMsg,
		Status:         domain.InquiryStatusNew,
		IdempotencyKey: strings.TrimSpace(in.IdempotencyKey),
		Metadata:       in.Metadata,
	}

	if err := s.store.CreateInquiryWithOutbox(ctx, inq, in.AttachmentIDs, "inquiry.submitted", ipAddress, userAgent); err != nil {
		return nil, err
	}
	inq.Message = in.Message
	return inq, nil
}

// GetInquiry fetches a single inquiry and its verified attachments.
func (s *AppService) GetInquiry(ctx context.Context, id string) (*domain.InquiryWithAttachments, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, domain.NewValidationError("invalid inquiry id", map[string]string{"id": "must be a valid UUID"})
	}
	res, err := s.store.GetInquiryByID(ctx, id)
	if err != nil {
		return nil, err
	}
	res.Message = s.decryptMessage(res.Message)
	return res, nil
}

// GetAttachmentDownloadURL generates a short-lived presigned GET URL for an attachment.
func (s *AppService) GetAttachmentDownloadURL(ctx context.Context, attachmentID string) (string, error) {
	if _, err := uuid.Parse(attachmentID); err != nil {
		return "", domain.NewValidationError("invalid attachment id", map[string]string{"id": "must be a valid UUID"})
	}
	if s.s3 == nil {
		return "", domain.ErrInternal
	}
	att, err := s.store.GetAttachmentByID(ctx, attachmentID)
	if err != nil {
		return "", err
	}
	return s.s3.PresignGet(ctx, att.S3Key, att.Filename)
}

// ListInquiries lists inquiries for authorized staff/admin users.
func (s *AppService) ListInquiries(ctx context.Context, status, inquiryType string, limit, offset int) ([]domain.Inquiry, error) {
	if status != "" && !domain.InquiryStatus(status).Valid() {
		return nil, domain.NewValidationError("invalid status filter", map[string]string{"status": "must be new, reviewing, contacted, or archived"})
	}
	if inquiryType != "" && !domain.InquiryType(inquiryType).Valid() {
		return nil, domain.NewValidationError("invalid inquiry_type filter", map[string]string{"inquiry_type": "must be investor, founder, enterprise_client, or general"})
	}
	items, err := s.store.ListInquiries(ctx, status, inquiryType, limit, offset)
	if err != nil {
		return nil, err
	}
	for i := range items {
		items[i].Message = s.decryptMessage(items[i].Message)
	}
	return items, nil
}

// UpdateInquiryStatus updates inquiry workflow status.
func (s *AppService) UpdateInquiryStatus(ctx context.Context, id string, status domain.InquiryStatus, actorID, ip, ua string) (*domain.Inquiry, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, domain.NewValidationError("invalid inquiry id", map[string]string{"id": "must be a valid UUID"})
	}
	if !status.Valid() {
		return nil, domain.NewValidationError("invalid status", map[string]string{
			"status": "must be one of: new, reviewing, contacted, archived",
		})
	}
	inq, err := s.store.UpdateInquiryStatus(ctx, id, status, actorID, ip, ua)
	if err != nil {
		return nil, err
	}
	inq.Message = s.decryptMessage(inq.Message)
	return inq, nil
}

func (s *AppService) decryptMessage(stored string) string {
	if plain, err := security.DecryptAESGCM(s.cfg.Security.EncryptionKey, stored); err == nil {
		return string(plain)
	}
	return stored
}

// ListServices returns published company services using Redis cache-aside.
func (s *AppService) ListServices(ctx context.Context) ([]domain.Service, error) {
	if s.redis != nil {
		var cached []domain.Service
		if hit, err := s.redis.GetJSON(ctx, servicesCacheKey, &cached); err == nil && hit {
			return cached, nil
		}
	}

	services, err := s.store.ListPublishedServices(ctx)
	if err != nil {
		return nil, err
	}

	if s.redis != nil {
		_ = s.redis.SetJSON(ctx, servicesCacheKey, services, 5*time.Minute)
	}
	return services, nil
}

// ListAllServices returns all services for admin management.
func (s *AppService) ListAllServices(ctx context.Context) ([]domain.Service, error) {
	return s.store.ListAllServices(ctx)
}

// CreateService creates a service offering and invalidates the public services cache.
func (s *AppService) CreateService(ctx context.Context, in OfferingInput) (*domain.Service, error) {
	in.Slug = strings.ToLower(strings.TrimSpace(in.Slug))
	in.Title = strings.TrimSpace(in.Title)
	in.Summary = strings.TrimSpace(in.Summary)
	if in.Slug == "" || in.Title == "" || in.Summary == "" {
		return nil, domain.NewValidationError("slug, title, and summary are required", nil)
	}
	svc := &domain.Service{
		Slug:         in.Slug,
		Title:        in.Title,
		Summary:      in.Summary,
		Deliverables: in.Deliverables,
		IsPublished:  in.IsPublished,
		SortOrder:    in.SortOrder,
	}
	if err := s.store.CreateService(ctx, svc); err != nil {
		return nil, err
	}
	s.invalidatePublicCaches(ctx)
	return svc, nil
}

// UpdateService updates an existing service and invalidates the public services cache.
func (s *AppService) UpdateService(ctx context.Context, id string, in OfferingInput) (*domain.Service, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, domain.NewValidationError("invalid service id", map[string]string{"id": "must be a valid UUID"})
	}
	in.Slug = strings.ToLower(strings.TrimSpace(in.Slug))
	in.Title = strings.TrimSpace(in.Title)
	in.Summary = strings.TrimSpace(in.Summary)
	if in.Slug == "" || in.Title == "" || in.Summary == "" {
		return nil, domain.NewValidationError("slug, title, and summary are required", nil)
	}
	svc := &domain.Service{
		ID:           id,
		Slug:         in.Slug,
		Title:        in.Title,
		Summary:      in.Summary,
		Deliverables: in.Deliverables,
		IsPublished:  in.IsPublished,
		SortOrder:    in.SortOrder,
	}
	if err := s.store.UpdateService(ctx, svc); err != nil {
		return nil, err
	}
	s.invalidatePublicCaches(ctx)
	return svc, nil
}

// DeleteService deletes a service and invalidates the public services cache.
func (s *AppService) DeleteService(ctx context.Context, id string) error {
	if _, err := uuid.Parse(id); err != nil {
		return domain.NewValidationError("invalid service id", map[string]string{"id": "must be a valid UUID"})
	}
	if err := s.store.DeleteService(ctx, id); err != nil {
		return err
	}
	s.invalidatePublicCaches(ctx)
	return nil
}

// PresignUpload issues a short-lived S3 presigned PUT URL and records a pending attachment.
func (s *AppService) PresignUpload(ctx context.Context, filename, contentType string, sizeBytes int64) (*PresignUploadResult, error) {
	if s.s3 == nil {
		return nil, domain.NewServiceUnavailableError("UPLOADS_UNAVAILABLE", "file upload storage is not configured")
	}
	res, err := s.s3.PresignPut(ctx, filename, contentType, sizeBytes)
	if err != nil {
		return nil, err
	}

	att := &domain.Attachment{
		S3Key:       res.S3Key,
		Filename:    filename,
		ContentType: contentType,
		SizeBytes:   sizeBytes,
		Status:      domain.AttachmentPending,
	}
	if err := s.store.CreateAttachment(ctx, att); err != nil {
		return nil, err
	}
	return &PresignUploadResult{
		AttachmentID: att.ID,
		UploadURL:    res.URL,
		S3Key:        res.S3Key,
		ExpiresAt:    res.ExpiresAt,
	}, nil
}

// GetCurrentUser returns the authenticated user's profile.
func (s *AppService) GetCurrentUser(ctx context.Context, userID string) (*domain.User, error) {
	return s.store.GetUserByID(ctx, userID)
}

// ListUsers returns all staff/admin/partner accounts.
func (s *AppService) ListUsers(ctx context.Context, limit, offset int) ([]domain.User, error) {
	return s.store.ListUsers(ctx, limit, offset)
}

// CreateUser creates a new staff/admin/partner account with Argon2id password hashing.
func (s *AppService) CreateUser(ctx context.Context, in CreateUserInput) (*domain.User, error) {
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.FullName = strings.TrimSpace(in.FullName)
	in.Role = RoleFromString(string(in.Role))
	if _, err := mail.ParseAddress(in.Email); err != nil || in.FullName == "" || len(in.Password) < 10 {
		return nil, domain.NewValidationError("valid email, full_name, and password (>= 10 chars) are required", nil)
	}
	if !in.Role.Valid() {
		return nil, domain.NewValidationError("role must be super_admin, admin, account_manager, support, staff, or partner", nil)
	}
	if in.Role.IsAdminLevel() && domain.Role(observability.ActorRoleFromContext(ctx)) != domain.RoleSuperAdmin {
		return nil, domain.NewForbiddenError("only a super_admin can provision admin or super_admin accounts")
	}
	hash, err := security.HashPassword(in.Password)
	if err != nil {
		return nil, err
	}
	u := &domain.User{
		Email:        in.Email,
		FullName:     in.FullName,
		PasswordHash: hash,
		Role:         in.Role,
		IsActive:     true,
	}
	if err := s.store.CreateUser(ctx, u); err != nil {
		return nil, err
	}
	return u, nil
}

// RegisterStaffAccount registers a new staff account via admin invite code (auto-activated)
// or open sign-up (pending admin approval). Self-registration as admin or partner requires an invite.
func (s *AppService) RegisterStaffAccount(ctx context.Context, in RegisterStaffInput) (*domain.User, error) {
	fields := make(map[string]string)

	in.FullName = strings.TrimSpace(in.FullName)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.InviteCode = strings.TrimSpace(in.InviteCode)
	in.Role = RoleFromString(string(in.Role))

	if len(in.FullName) < 2 || len(in.FullName) > 120 {
		fields["full_name"] = "must be between 2 and 120 characters"
	}
	if cleanEmail, errMsg := ValidateStrictEmail(in.Email); errMsg != "" {
		fields["email"] = errMsg
	} else {
		in.Email = cleanEmail
	}
	if pwErr := ValidatePasswordStrength(in.Password); pwErr != "" {
		fields["password"] = pwErr
	}

	if in.InviteCode == "" {
		switch in.Role {
		case domain.RoleAccountManager, domain.RoleSupport, domain.RoleStaff:
		default:
			fields["role"] = "must be one of: account_manager, support, staff"
		}
	}

	if len(fields) > 0 {
		return nil, domain.NewValidationError("invalid registration payload", fields)
	}

	assignedRole := in.Role
	isActive := false
	var invite *domain.StaffInvite

	if in.InviteCode != "" {
		if s.store == nil {
			return nil, domain.ErrInternal
		}
		tokenHash := security.HashToken(in.InviteCode)
		var err error
		invite, err = s.store.GetValidStaffInviteByTokenHash(ctx, tokenHash)
		if err != nil {
			return nil, err
		}
		if invite.Email != "" && !strings.EqualFold(invite.Email, in.Email) {
			return nil, domain.NewValidationError("invite code does not match email address", map[string]string{
				"invite_code": "issued for a different email address",
			})
		}
		assignedRole = invite.Role
		isActive = true
	}

	hash, err := security.HashPassword(in.Password)
	if err != nil {
		return nil, err
	}

	u := &domain.User{
		Email:        in.Email,
		FullName:     in.FullName,
		PasswordHash: hash,
		Role:         assignedRole,
		IsActive:     isActive,
	}
	if err := s.store.CreateUser(ctx, u); err != nil {
		return nil, err
	}

	if invite != nil {
		if err := s.store.MarkStaffInviteUsed(ctx, invite.ID); err != nil {
			return nil, err
		}
		_ = s.store.MarkUserEmailVerified(ctx, u.Email)
	} else {
		_ = s.SendVerificationOTP(ctx, u.Email, u.FullName)
	}

	return u, nil
}

// CreateStaffInvite generates a single-use staff registration invite code (valid for 7 days).
func (s *AppService) CreateStaffInvite(ctx context.Context, adminID, email string, role domain.Role) (string, *domain.StaffInvite, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	role = RoleFromString(string(role))

	fields := make(map[string]string)
	if _, err := mail.ParseAddress(email); err != nil {
		fields["email"] = "must be a valid email address"
	}
	if !role.Valid() {
		fields["role"] = "must be one of: super_admin, admin, account_manager, support, staff, partner"
	} else if role.IsAdminLevel() && domain.Role(observability.ActorRoleFromContext(ctx)) != domain.RoleSuperAdmin {
		return "", nil, domain.NewForbiddenError("only a super_admin can issue admin or super_admin invites")
	}
	if len(fields) > 0 {
		return "", nil, domain.NewValidationError("invalid staff invite payload", fields)
	}

	rawCode, err := security.RandomToken(24)
	if err != nil {
		return "", nil, err
	}

	var invitedBy *string
	if adminID != "" {
		invitedBy = &adminID
	}

	inv := &domain.StaffInvite{
		Email:     email,
		Role:      role,
		TokenHash: security.HashToken(rawCode),
		InvitedBy: invitedBy,
		ExpiresAt: time.Now().UTC().Add(7 * 24 * time.Hour),
	}
	if err := s.store.CreateStaffInvite(ctx, inv); err != nil {
		return "", nil, err
	}

	_ = s.sendTransactionalEmail(
		ctx,
		email,
		"0906 Technologies — Staff Portal Invitation",
		renderBrandedEmail(
			"You're Invited to 0906 Portal",
			"Hello,",
			fmt.Sprintf("You have been invited to join the 0906 Technologies CRM & Portal with the %s role. Use the one-time invite code below when creating your account at /portal/login (valid for 7 days).", string(role)),
			rawCode,
		),
	)

	return rawCode, inv, nil
}

// ListStaffInvites returns recent staff registration invites.
func (s *AppService) ListStaffInvites(ctx context.Context) ([]domain.StaffInvite, error) {
	return s.store.ListStaffInvites(ctx)
}

// ListAuditLogs returns recent immutable audit log records.
func (s *AppService) ListAuditLogs(ctx context.Context, limit, offset int) ([]domain.AuditLog, error) {
	return s.store.ListAuditLogs(ctx, limit, offset)
}

// ListAuditLogsFiltered returns paginated immutable audit log records with actor metadata and total count.
func (s *AppService) ListAuditLogsFiltered(ctx context.Context, limit, offset int, action, resourceType, query string) ([]domain.AuditLog, int, error) {
	return s.store.ListAuditLogsFiltered(ctx, limit, offset, strings.TrimSpace(action), strings.TrimSpace(resourceType), strings.TrimSpace(query))
}

// GetSiteSettings returns all persisted site configuration documents.
func (s *AppService) GetSiteSettings(ctx context.Context) (map[string]json.RawMessage, error) {
	return s.store.GetSiteSettings(ctx)
}

// Login authenticates a user and issues an access JWT + Redis-backed refresh token.
func (s *AppService) Login(ctx context.Context, email, password string) (*TokenPair, error) {
	return s.LoginWithMFA(ctx, email, password, "")
}

// LoginWithMFA authenticates a user, enforcing TOTP/recovery code verification when MFA is enabled.
func (s *AppService) LoginWithMFA(ctx context.Context, email, password, mfaCode string) (*TokenPair, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || password == "" {
		return nil, domain.NewValidationError("email and password are required", nil)
	}

	if s.redis != nil {
		if locked, err := s.redis.IsLoginLocked(ctx, email, 5); err == nil && locked {
			return nil, &domain.AppError{
				Err:     domain.ErrRateLimited,
				Code:    "ACCOUNT_LOCKED",
				Message: "too many failed login attempts, please try again later",
			}
		}
	}

	user, err := s.store.GetUserByEmail(ctx, email)
	if err != nil {
		if s.redis != nil {
			_ = s.redis.RecordFailedLogin(ctx, email, 15*time.Minute)
		}
		return nil, domain.NewUnauthorizedError("invalid credentials")
	}
	if !user.IsActive {
		return nil, domain.NewForbiddenError("account is disabled")
	}

	ok, err := security.VerifyPassword(password, user.PasswordHash)
	if err != nil || !ok {
		if s.redis != nil {
			_ = s.redis.RecordFailedLogin(ctx, email, 15*time.Minute)
		}
		return nil, domain.NewUnauthorizedError("invalid credentials")
	}

	// Enforce 2FA/MFA when enabled on the user account
	if mfaEnabled, mfaErr := s.GetMFAStatus(ctx, user.ID); mfaErr == nil && mfaEnabled {
		if strings.TrimSpace(mfaCode) == "" {
			return nil, &domain.AppError{
				Err:     domain.ErrUnauthorized,
				Code:    "MFA_REQUIRED",
				Message: "two-factor authentication code is required",
			}
		}
		validMFA, _ := s.VerifyUserMFACode(ctx, user.ID, mfaCode)
		if !validMFA {
			if s.redis != nil {
				_ = s.redis.RecordFailedLogin(ctx, email, 15*time.Minute)
			}
			return nil, domain.NewUnauthorizedError("invalid 6-digit authenticator or recovery code")
		}
	}

	if s.redis != nil {
		_ = s.redis.ClearFailedLogins(ctx, email)
	}
	return s.issueTokenPair(ctx, user)
}

// Refresh rotates a refresh token and returns a new TokenPair.
func (s *AppService) Refresh(ctx context.Context, refreshToken string) (*TokenPair, error) {
	if strings.TrimSpace(refreshToken) == "" {
		return nil, domain.NewUnauthorizedError("missing refresh token")
	}

	userID, err := s.redis.ValidateAndRotateRefreshToken(ctx, refreshToken)
	if err != nil || userID == "" {
		return nil, domain.NewUnauthorizedError("invalid or expired refresh token")
	}

	user, err := s.store.GetUserByID(ctx, userID)
	if err != nil || !user.IsActive {
		return nil, domain.NewUnauthorizedError("user unavailable")
	}
	return s.issueTokenPair(ctx, user)
}

// Logout revokes both the refresh token and the active access token JTI.
func (s *AppService) Logout(ctx context.Context, refreshToken, accessJTI string) error {
	if s.redis == nil {
		return nil
	}
	if accessJTI != "" {
		_ = s.redis.RevokeAccessTokenJTI(ctx, accessJTI, s.cfg.Security.AccessTTL)
	}
	if strings.TrimSpace(refreshToken) != "" {
		return s.redis.RevokeRefreshToken(ctx, refreshToken)
	}
	return nil
}

func (s *AppService) issueTokenPair(ctx context.Context, user *domain.User) (*TokenPair, error) {
	now := time.Now().UTC()
	claims := security.Claims{
		Sub:  user.ID,
		Role: string(user.Role),
		JTI:  uuid.NewString(),
		Iat:  now.Unix(),
		Exp:  now.Add(s.cfg.Security.AccessTTL).Unix(),
	}

	accessToken, err := security.SignJWT(s.cfg.Security.JWTSecret, claims)
	if err != nil {
		return nil, err
	}

	refreshToken, err := security.RandomToken(32)
	if err != nil {
		return nil, err
	}

	if err := s.redis.StoreRefreshToken(ctx, refreshToken, user.ID, s.cfg.Security.RefreshTTL); err != nil {
		return nil, err
	}

	return &TokenPair{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresIn:    int64(s.cfg.Security.AccessTTL.Seconds()),
		User:         user,
	}, nil
}
