package httptransport

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/0906TechConsult/backend/internal/service"
	"github.com/go-chi/chi/v5"
)

const maxJSONBodyBytes = 1 << 20 // 1 MiB

// ReadinessChecker checks backing store connectivity for /readyz.
type ReadinessChecker interface {
	Ping(ctx context.Context) error
}

type Handler struct {
	svc   *service.AppService
	db    ReadinessChecker
	redis ReadinessChecker
	log   *slog.Logger
}

func NewHandler(svc *service.AppService, db, rdb ReadinessChecker, log *slog.Logger) *Handler {
	return &Handler{
		svc:   svc,
		db:    db,
		redis: rdb,
		log:   log,
	}
}

func (h *Handler) Healthz(w http.ResponseWriter, _ *http.Request) {
	WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) Readyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	if err := h.db.Ping(ctx); err != nil {
		WriteError(w, r, h.log, domain.ErrInternal)
		return
	}
	if h.redis != nil {
		if err := h.redis.Ping(ctx); err != nil {
			WriteError(w, r, h.log, domain.ErrInternal)
			return
		}
	}
	WriteJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func (h *Handler) ListServices(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListServices(r.Context())
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"services": items})
}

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
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, h.log, err)
		return
	}

	pair, err := h.svc.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, pair)
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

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

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	var req refreshRequest
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, h.log, err)
		return
	}

	if err := h.svc.Logout(r.Context(), req.RefreshToken); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"logged_out": true})
}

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

func (h *Handler) AdminUpdateInquiryStatus(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req updateStatusRequest
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, h.log, err)
		return
	}

	// Actor ID is attached by AuthMiddleware; fallback empty if absent in unit tests.
	inq, err := h.svc.UpdateInquiryStatus(r.Context(), id, req.Status, "", clientIP(r), r.UserAgent())
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, inq)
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
	return nil
}
