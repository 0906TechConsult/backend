package httptransport

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/0906TechConsult/backend/internal/observability"
	"github.com/0906TechConsult/backend/internal/repository/postgres"
	"github.com/go-chi/chi/v5"
)

// AdminListApprovals lists governance approval requests.
func (h *Handler) AdminListApprovals(w http.ResponseWriter, r *http.Request) {
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	items, err := h.svc.ListApprovalRequests(r.Context(), status, 50)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"approvals": items})
}

type createApprovalInput struct {
	ActionType string          `json:"action_type"`
	TargetType string          `json:"target_type"`
	TargetID   string          `json:"target_id"`
	Title      string          `json:"title"`
	Payload    json.RawMessage `json:"payload"`
}

// AdminCreateApproval submits a new governance approval request.
func (h *Handler) AdminCreateApproval(w http.ResponseWriter, r *http.Request) {
	var in createApprovalInput
	if err := decodeJSON(w, r, &in); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	if strings.TrimSpace(in.ActionType) == "" || strings.TrimSpace(in.Title) == "" {
		WriteError(w, r, h.log, domain.NewValidationError("action_type and title are required", nil))
		return
	}
	actor := observability.ActorIDFromContext(r.Context())
	var actorPtr *string
	if actor != "" {
		actorPtr = &actor
	}
	req := &postgres.ApprovalRequest{
		ActionType:  strings.TrimSpace(in.ActionType),
		TargetType:  strings.TrimSpace(in.TargetType),
		TargetID:    strings.TrimSpace(in.TargetID),
		Title:       strings.TrimSpace(in.Title),
		Payload:     in.Payload,
		RequestedBy: actorPtr,
	}
	if err := h.svc.CreateApprovalRequest(r.Context(), req); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	h.svc.RecordAdminAudit(r.Context(), actor, "approval.requested", "approval_request", req.ID, clientIP(r), r.UserAgent(), map[string]any{"action_type": req.ActionType, "title": req.Title})
	WriteJSON(w, http.StatusCreated, req)
}

type reviewApprovalInput struct {
	Decision string `json:"decision"` // approved | rejected
	Note     string `json:"note"`
}

// AdminReviewApproval approves or rejects a pending governance request.
func (h *Handler) AdminReviewApproval(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var in reviewApprovalInput
	if err := decodeJSON(w, r, &in); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	decision := strings.ToLower(strings.TrimSpace(in.Decision))
	if decision != "approved" && decision != "rejected" {
		WriteError(w, r, h.log, domain.NewValidationError("decision must be 'approved' or 'rejected'", nil))
		return
	}
	actor := observability.ActorIDFromContext(r.Context())
	res, err := h.svc.ReviewApprovalRequest(r.Context(), id, actor, decision, strings.TrimSpace(in.Note))
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	h.svc.RecordAdminAudit(r.Context(), actor, "approval."+decision, "approval_request", res.ID, clientIP(r), r.UserAgent(), map[string]any{"note": in.Note})
	WriteJSON(w, http.StatusOK, res)
}
