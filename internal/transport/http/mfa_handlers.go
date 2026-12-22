package httptransport

import (
	"net/http"

	"github.com/0906TechConsult/backend/internal/observability"
)

// AuthMFAStatus returns whether MFA is enabled for the authenticated user.
func (h *Handler) AuthMFAStatus(w http.ResponseWriter, r *http.Request) {
	actorID := observability.ActorIDFromContext(r.Context())
	enabled, err := h.svc.GetMFAStatus(r.Context(), actorID)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"mfa_enabled": enabled})
}

// AuthMFAEnroll initiates TOTP MFA enrollment for the authenticated user.
func (h *Handler) AuthMFAEnroll(w http.ResponseWriter, r *http.Request) {
	actorID := observability.ActorIDFromContext(r.Context())
	user, err := h.svc.GetCurrentUser(r.Context(), actorID)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	res, err := h.svc.EnrollMFA(r.Context(), actorID, user.Email)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

type mfaConfirmRequest struct {
	Secret string `json:"secret"`
	Code   string `json:"code"`
}

// AuthMFAConfirm verifies the TOTP code and activates MFA for the authenticated user.
func (h *Handler) AuthMFAConfirm(w http.ResponseWriter, r *http.Request) {
	actorID := observability.ActorIDFromContext(r.Context())
	var req mfaConfirmRequest
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	codes, err := h.svc.ConfirmMFA(r.Context(), actorID, req.Secret, req.Code)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	h.svc.RecordAdminAudit(r.Context(), actorID, "mfa.enrolled", "user", actorID, clientIP(r), r.UserAgent(), nil)
	WriteJSON(w, http.StatusOK, map[string]any{"mfa_enabled": true, "recovery_codes": codes})
}

type mfaDisableRequest struct {
	Code string `json:"code"`
}

// AuthMFADisable disables MFA after verifying a valid TOTP or recovery code.
func (h *Handler) AuthMFADisable(w http.ResponseWriter, r *http.Request) {
	actorID := observability.ActorIDFromContext(r.Context())
	var req mfaDisableRequest
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	if err := h.svc.DisableMFA(r.Context(), actorID, req.Code); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	h.svc.RecordAdminAudit(r.Context(), actorID, "mfa.disabled", "user", actorID, clientIP(r), r.UserAgent(), nil)
	WriteJSON(w, http.StatusOK, map[string]bool{"mfa_enabled": false})
}
