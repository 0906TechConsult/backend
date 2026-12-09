package service

import (
	"context"
	"encoding/json"
	"net/mail"
	"strings"
	"time"

	"github.com/0906TechConsult/backend/internal/config"
	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/0906TechConsult/backend/internal/infrastructure/s3"
	"github.com/0906TechConsult/backend/internal/repository/postgres"
	"github.com/0906TechConsult/backend/internal/repository/redis"
	"github.com/0906TechConsult/backend/internal/security"
	"github.com/google/uuid"
)

const servicesCacheKey = "published_services_v1"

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

type PresignUploadResult struct {
	AttachmentID string    `json:"attachment_id"`
	UploadURL    string    `json:"upload_url"`
	S3Key        string    `json:"s3_key"`
	ExpiresAt    time.Time `json:"expires_at"`
}

type ServiceInput struct {
	Slug         string          `json:"slug"`
	Title        string          `json:"title"`
	Summary      string          `json:"summary"`
	Deliverables json.RawMessage `json:"deliverables"`
	IsPublished  bool            `json:"is_published"`
	SortOrder    int             `json:"sort_order"`
}

type CreateUserInput struct {
	Email    string      `json:"email"`
	FullName string      `json:"full_name"`
	Password string      `json:"password"`
	Role     domain.Role `json:"role"`
}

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
		fields["inquiry_type"] = "must be one of: investor, founder, enterprise_client, general"
	}
	if len(in.FullName) < 2 || len(in.FullName) > 120 {
		fields["full_name"] = "must be between 2 and 120 characters"
	}
	if _, err := mail.ParseAddress(in.Email); err != nil {
		fields["email"] = "must be a valid email address"
	}
	if len(in.Message) < 10 || len(in.Message) > 5000 {
		fields["message"] = "must be between 10 and 5000 characters"
	}
	if len(fields) > 0 {
		return nil, domain.NewValidationError("invalid inquiry payload", fields)
	}

	inq := &domain.Inquiry{
		InquiryType:    in.InquiryType,
		FullName:       in.FullName,
		Email:          in.Email,
		Company:        strings.TrimSpace(in.Company),
		RoleTitle:      strings.TrimSpace(in.RoleTitle),
		BudgetTier:     strings.TrimSpace(in.BudgetTier),
		Message:        in.Message,
		Status:         domain.InquiryStatusNew,
		IdempotencyKey: strings.TrimSpace(in.IdempotencyKey),
		Metadata:       in.Metadata,
	}

	if err := s.store.CreateInquiryWithOutbox(ctx, inq, in.AttachmentIDs, "inquiry.submitted", ipAddress, userAgent); err != nil {
		return nil, err
	}
	return inq, nil
}

// GetInquiry fetches a single inquiry and its verified attachments.
func (s *AppService) GetInquiry(ctx context.Context, id string) (*domain.InquiryWithAttachments, error) {
	return s.store.GetInquiryByID(ctx, id)
}

// GetAttachmentDownloadURL generates a short-lived presigned GET URL for an attachment.
func (s *AppService) GetAttachmentDownloadURL(ctx context.Context, attachmentID string) (string, error) {
	if s.s3 == nil {
		return "", domain.ErrInternal
	}
	att, err := s.store.GetAttachmentByID(ctx, attachmentID)
	if err != nil {
		return "", err
	}
	return s.s3.PresignGet(ctx, att.S3Key)
}

// ListInquiries lists inquiries for authorized staff/admin users.
func (s *AppService) ListInquiries(ctx context.Context, status, inquiryType string, limit, offset int) ([]domain.Inquiry, error) {
	return s.store.ListInquiries(ctx, status, inquiryType, limit, offset)
}

// UpdateInquiryStatus updates inquiry workflow status.
func (s *AppService) UpdateInquiryStatus(ctx context.Context, id string, status domain.InquiryStatus, actorID, ip, ua string) (*domain.Inquiry, error) {
	if !status.Valid() {
		return nil, domain.NewValidationError("invalid status", map[string]string{
			"status": "must be one of: new, reviewing, contacted, archived",
		})
	}
	return s.store.UpdateInquiryStatus(ctx, id, status, actorID, ip, ua)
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
func (s *AppService) CreateService(ctx context.Context, in ServiceInput) (*domain.Service, error) {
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
	if s.redis != nil {
		_ = s.redis.DeleteCache(ctx, servicesCacheKey)
	}
	return svc, nil
}

// UpdateService updates an existing service and invalidates the public services cache.
func (s *AppService) UpdateService(ctx context.Context, id string, in ServiceInput) (*domain.Service, error) {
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
	if s.redis != nil {
		_ = s.redis.DeleteCache(ctx, servicesCacheKey)
	}
	return svc, nil
}

// DeleteService deletes a service and invalidates the public services cache.
func (s *AppService) DeleteService(ctx context.Context, id string) error {
	if err := s.store.DeleteService(ctx, id); err != nil {
		return err
	}
	if s.redis != nil {
		_ = s.redis.DeleteCache(ctx, servicesCacheKey)
	}
	return nil
}

// PresignUpload issues a short-lived S3 presigned PUT URL and records a pending attachment.
func (s *AppService) PresignUpload(ctx context.Context, filename, contentType string, sizeBytes int64) (*PresignUploadResult, error) {
	if s.s3 == nil {
		return nil, domain.ErrInternal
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
	if _, err := mail.ParseAddress(in.Email); err != nil || in.FullName == "" || len(in.Password) < 10 {
		return nil, domain.NewValidationError("valid email, full_name, and password (>= 10 chars) are required", nil)
	}
	if in.Role != domain.RoleAdmin && in.Role != domain.RoleStaff && in.Role != domain.RolePartner {
		return nil, domain.NewValidationError("role must be admin, staff, or partner", nil)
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

// ListAuditLogs returns recent immutable audit log records.
func (s *AppService) ListAuditLogs(ctx context.Context, limit, offset int) ([]domain.AuditLog, error) {
	return s.store.ListAuditLogs(ctx, limit, offset)
}

// Login authenticates a user and issues an access JWT + Redis-backed refresh token.
func (s *AppService) Login(ctx context.Context, email, password string) (*TokenPair, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || password == "" {
		return nil, domain.NewValidationError("email and password are required", nil)
	}

	user, err := s.store.GetUserByEmail(ctx, email)
	if err != nil {
		return nil, domain.NewUnauthorizedError("invalid credentials")
	}
	if !user.IsActive {
		return nil, domain.NewForbiddenError("account is disabled")
	}

	ok, err := security.VerifyPassword(password, user.PasswordHash)
	if err != nil || !ok {
		return nil, domain.NewUnauthorizedError("invalid credentials")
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

// Logout revokes a refresh token.
func (s *AppService) Logout(ctx context.Context, refreshToken string) error {
	if strings.TrimSpace(refreshToken) == "" {
		return nil
	}
	return s.redis.RevokeRefreshToken(ctx, refreshToken)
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
