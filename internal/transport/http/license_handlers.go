package httptransport

import (
	"net/http"

	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/0906TechConsult/backend/internal/observability"
	"github.com/go-chi/chi/v5"
)

// GetLicenseStatus returns an HMAC-signed retainer status payload for client apps/websites.
func (h *Handler) GetLicenseStatus(w http.ResponseWriter, r *http.Request) {
	platformID := r.URL.Query().Get("platform_id")
	res, err := h.svc.GetSignedLicenseStatus(r.Context(), platformID)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

type updateSubscriptionStatusRequest struct {
	Status string `json:"status"`
}

// AdminUpdateSubscriptionStatus overrides a client subscription status and writes an audit entry.
func (h *Handler) AdminUpdateSubscriptionStatus(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req updateSubscriptionStatusRequest
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	status := domain.SubscriptionStatus(req.Status)
	if err := h.svc.UpdateSubscriptionStatus(r.Context(), id, status); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	h.svc.RecordAdminAudit(
		r.Context(),
		observability.ActorIDFromContext(r.Context()),
		"subscription.status_updated",
		"client_subscription",
		id,
		clientIP(r),
		r.UserAgent(),
		map[string]any{"status": req.Status},
	)
	WriteJSON(w, http.StatusOK, map[string]string{"id": id, "status": req.Status})
}
