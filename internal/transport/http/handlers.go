package httptransport

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/0906TechConsult/backend/internal/observability"
	"github.com/0906TechConsult/backend/internal/service"
	"github.com/go-chi/chi/v5"
)

const maxJSONBodyBytes = 1 << 20 // 1 MiB

// ReadinessChecker checks backing store connectivity for /readyz.
type ReadinessChecker interface {
	Ping(ctx context.Context) error
}

// Handler implements HTTP endpoints for public, auth, and admin routes.
type Handler struct {
	svc   *service.AppService
	db    ReadinessChecker
	redis ReadinessChecker
	s3    ReadinessChecker
	log   *slog.Logger
}

// NewHandler constructs a Handler with service, readiness, and logger dependencies.
func NewHandler(svc *service.AppService, db, rdb ReadinessChecker, log *slog.Logger, s3Checker ...ReadinessChecker) *Handler {
	var s3c ReadinessChecker
	if len(s3Checker) > 0 {
		s3c = s3Checker[0]
	}
	return &Handler{
		svc:   svc,
		db:    db,
		redis: rdb,
		s3:    s3c,
		log:   log,
	}
}

// Healthz handles liveness probe requests.
func (h *Handler) Healthz(w http.ResponseWriter, _ *http.Request) {
	WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// Readyz handles readiness probe requests across Postgres, Redis, and S3.
func (h *Handler) Readyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	checks := map[string]string{
		"postgres": "ok",
		"redis":    "disabled",
		"s3":       "disabled",
	}

	if err := h.db.Ping(ctx); err != nil {
		checks["postgres"] = "unhealthy"
		WriteJSON(w, http.StatusServiceUnavailable, map[string]any{
			"status": "degraded",
			"checks": checks,
		})
		return
	}
	if h.redis != nil {
		if err := h.redis.Ping(ctx); err != nil {
			checks["redis"] = "unhealthy"
			WriteJSON(w, http.StatusServiceUnavailable, map[string]any{
				"status": "degraded",
				"checks": checks,
			})
			return
		}
		checks["redis"] = "ok"
	}
	if h.s3 != nil {
		if err := h.s3.Ping(ctx); err != nil {
			checks["s3"] = "unhealthy"
		} else {
			checks["s3"] = "ok"
		}
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"status": "ready",
		"checks": checks,
	})
}

// Metrics exposes Prometheus text exposition telemetry counters.
func (h *Handler) Metrics(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, observability.Metrics.RenderPrometheus())
}

// ListServices returns published company services.
func (h *Handler) ListServices(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListServices(r.Context())
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"services": items})
}

// SubmitInquiry validates and persists a public inquiry.
func (h *Handler) SubmitInquiry(w http.ResponseWriter, r *http.Request) {
	var in service.CreateInquiryInput
	if err := decodeJSON(w, r, &in); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	if in.IdempotencyKey == "" {
		in.IdempotencyKey = strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	}

	inq, err := h.svc.SubmitInquiry(r.Context(), in, clientIP(r), r.UserAgent())
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusCreated, inq)
}

type presignRequest struct {
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
}

// PresignUpload generates a presigned S3 PUT URL for inquiry attachments.
func (h *Handler) PresignUpload(w http.ResponseWriter, r *http.Request) {
	var req presignRequest
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, h.log, err)
		return
	}

	res, err := h.svc.PresignUpload(r.Context(), req.Filename, req.ContentType, req.SizeBytes)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	MFACode  string `json:"mfa_code,omitempty"`
}

// Login authenticates a portal user and returns a JWT/refresh token pair.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, h.log, err)
		return
	}

	pair, err := h.svc.LoginWithMFA(r.Context(), req.Email, req.Password, req.MFACode)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, pair)
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

// Refresh rotates a refresh token and issues a new token pair.
func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	var req refreshRequest
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, h.log, err)
		return
	}

	pair, err := h.svc.Refresh(r.Context(), req.RefreshToken)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, pair)
}

// Logout revokes the active access token JTI and refresh token.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	var req refreshRequest
	if r.ContentLength != 0 {
		if err := decodeJSON(w, r, &req); err != nil {
			WriteError(w, r, h.log, err)
			return
		}
	}

	jti := observability.TokenJTIFromContext(r.Context())
	if err := h.svc.Logout(r.Context(), req.RefreshToken, jti); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"logged_out": true})
}

// AdminListInquiries returns paginated inquiries for authorized portal users.
func (h *Handler) AdminListInquiries(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))

	items, err := h.svc.ListInquiries(r.Context(), q.Get("status"), q.Get("inquiry_type"), limit, offset)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"inquiries": items})
}

type updateStatusRequest struct {
	Status domain.InquiryStatus `json:"status"`
}

// AdminUpdateInquiryStatus updates an inquiry's triage status.
func (h *Handler) AdminUpdateInquiryStatus(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req updateStatusRequest
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, h.log, err)
		return
	}

	inq, err := h.svc.UpdateInquiryStatus(r.Context(), id, req.Status, observability.ActorIDFromContext(r.Context()), clientIP(r), r.UserAgent())
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, inq)
}

// AuthMe returns the currently authenticated user's profile.
func (h *Handler) AuthMe(w http.ResponseWriter, r *http.Request) {
	actorID := observability.ActorIDFromContext(r.Context())
	user, err := h.svc.GetCurrentUser(r.Context(), actorID)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, user)
}

// AdminGetInquiry returns an inquiry and its verified attachments.
func (h *Handler) AdminGetInquiry(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	inq, err := h.svc.GetInquiry(r.Context(), id)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, inq)
}

// AdminGetAttachmentURL returns a short-lived presigned download URL for an attachment.
func (h *Handler) AdminGetAttachmentURL(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	url, err := h.svc.GetAttachmentDownloadURL(r.Context(), id)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{"download_url": url})
}

// AdminListServices returns all services (published and draft).
func (h *Handler) AdminListServices(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListAllServices(r.Context())
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"services": items})
}

// AdminCreateService creates a new service offering.
func (h *Handler) AdminCreateService(w http.ResponseWriter, r *http.Request) {
	var in service.OfferingInput
	if err := decodeJSON(w, r, &in); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	svc, err := h.svc.CreateService(r.Context(), in)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusCreated, svc)
}

// AdminUpdateService updates an existing service offering.
func (h *Handler) AdminUpdateService(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var in service.OfferingInput
	if err := decodeJSON(w, r, &in); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	svc, err := h.svc.UpdateService(r.Context(), id, in)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, svc)
}

// AdminDeleteService deletes a service offering.
func (h *Handler) AdminDeleteService(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.svc.DeleteService(r.Context(), id); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// AdminListUsers returns paginated portal user accounts.
func (h *Handler) AdminListUsers(w http.ResponseWriter, r *http.Request) {
	limit, offset := parsePagination(r)
	users, err := h.svc.ListUsers(r.Context(), limit, offset)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"users": users})
}

// AdminCreateUser creates a new portal user account.
func (h *Handler) AdminCreateUser(w http.ResponseWriter, r *http.Request) {
	var in service.CreateUserInput
	if err := decodeJSON(w, r, &in); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	u, err := h.svc.CreateUser(r.Context(), in)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusCreated, u)
}

// SetupStatus reports whether initial Super Admin bootstrapping is available.
func (h *Handler) SetupStatus(w http.ResponseWriter, r *http.Request) {
	status, err := h.svc.GetSuperAdminSetupStatus(r.Context())
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, status)
}

// SetupSuperAdmin creates the initial Super Admin account (auto-locks once one exists).
func (h *Handler) SetupSuperAdmin(w http.ResponseWriter, r *http.Request) {
	var in service.BootstrapSuperAdminInput
	if err := decodeJSON(w, r, &in); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	pair, err := h.svc.BootstrapSuperAdmin(r.Context(), in)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusCreated, pair)
}

// ForgotPassword sends a 6-digit password reset OTP email.
func (h *Handler) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email string `json:"email"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	if err := h.svc.RequestPasswordResetOTP(r.Context(), body.Email); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{
		"message": "If an account exists for that email, a 6-digit reset code has been sent.",
	})
}

// ResetPassword verifies a 6-digit OTP and updates the account password.
func (h *Handler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email       string `json:"email"`
		Code        string `json:"code"`
		NewPassword string `json:"new_password"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	if err := h.svc.ResetPasswordWithOTP(r.Context(), body.Email, body.Code, body.NewPassword); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{
		"message": "Password reset successful. You can now sign in.",
	})
}

// VerifyEmailOTP verifies a 6-digit email verification OTP.
func (h *Handler) VerifyEmailOTP(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	if err := h.svc.VerifyEmailWithOTP(r.Context(), body.Email, body.Code); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{
		"message": "Email verified successfully.",
	})
}

// ResendEmailOTP resends a 6-digit email verification OTP.
func (h *Handler) ResendEmailOTP(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email string `json:"email"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	if err := h.svc.SendVerificationOTP(r.Context(), body.Email, ""); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{
		"message": "Verification code sent.",
	})
}

// Register handles public staff account registration (via invite code or pending admin approval).
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var in service.RegisterStaffInput
	if err := decodeJSON(w, r, &in); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	u, err := h.svc.RegisterStaffAccount(r.Context(), in)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	if u.IsActive {
		pair, err := h.svc.Login(r.Context(), u.Email, in.Password)
		if err == nil {
			WriteJSON(w, http.StatusCreated, pair)
			return
		}
	}
	WriteJSON(w, http.StatusCreated, map[string]any{
		"user":             u,
		"pending_approval": !u.IsActive,
		"message":          "Account registered and pending administrator approval.",
	})
}

// AdminListStaffInvites returns recent single-use staff registration invites.
func (h *Handler) AdminListStaffInvites(w http.ResponseWriter, r *http.Request) {
	invites, err := h.svc.ListStaffInvites(r.Context())
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"invites": invites})
}

// AdminCreateStaffInvite generates a single-use staff invite code for a target email & role.
func (h *Handler) AdminCreateStaffInvite(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email string      `json:"email"`
		Role  domain.Role `json:"role"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	adminID := observability.ActorIDFromContext(r.Context())
	rawCode, inv, err := h.svc.CreateStaffInvite(r.Context(), adminID, body.Email, body.Role)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]any{
		"invite_code": rawCode,
		"invite":      inv,
	})
}

// AdminListAuditLogs returns paginated immutable audit log entries with optional filters.
func (h *Handler) AdminListAuditLogs(w http.ResponseWriter, r *http.Request) {
	limit, offset := parsePagination(r)
	q := r.URL.Query()
	action := q.Get("action")
	resourceType := q.Get("resource_type")
	search := q.Get("q")

	logs, total, err := h.svc.ListAuditLogsFiltered(r.Context(), limit, offset, action, resourceType, search)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"audit_logs": logs,
		"total":      total,
		"limit":      limit,
		"offset":     offset,
	})
}

func parsePagination(r *http.Request) (limit, offset int) {
	q := r.URL.Query()
	limit, _ = strconv.Atoi(q.Get("limit"))
	offset, _ = strconv.Atoi(q.Get("offset"))
	if limit <= 0 {
		limit = 50
	} else if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return domain.NewValidationError("malformed JSON payload", map[string]string{
			"body": err.Error(),
		})
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return domain.NewValidationError("unexpected trailing data in JSON body", map[string]string{
			"body": "must contain a single JSON value",
		})
	}
	return nil
}
