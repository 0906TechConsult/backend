package httptransport

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/0906TechConsult/backend/internal/observability"
	"github.com/0906TechConsult/backend/internal/service"
	"github.com/go-chi/chi/v5"
)

func (h *Handler) PublicBootstrap(w http.ResponseWriter, r *http.Request) {
	data, err := h.svc.GetPublicBootstrap(r.Context())
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, data)
}

func (h *Handler) ListProjects(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListProjects(r.Context())
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"projects": items})
}

func (h *Handler) GetProjectBySlug(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	item, err := h.svc.GetProjectBySlug(r.Context(), slug)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) ListTeam(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListTeam(r.Context())
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"team": items})
}

func (h *Handler) ListFAQs(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListFAQs(r.Context())
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"faqs": items})
}

type subscribeRequest struct {
	Email          string `json:"email"`
	SubscriberType string `json:"subscriber_type"`
}

func (h *Handler) Subscribe(w http.ResponseWriter, r *http.Request) {
	var req subscribeRequest
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	sub, err := h.svc.Subscribe(r.Context(), req.Email, req.SubscriberType)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusCreated, sub)
}

func (h *Handler) AdminUpsertSiteSetting(w http.ResponseWriter, r *http.Request) {
	key := chi.URLParam(r, "key")
	var value json.RawMessage
	if err := decodeJSON(w, r, &value); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	res, err := h.svc.UpsertSiteSetting(r.Context(), key, value)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) AdminCreateProject(w http.ResponseWriter, r *http.Request) {
	var in service.ProjectInput
	if err := decodeJSON(w, r, &in); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	res, err := h.svc.CreateProject(r.Context(), in)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusCreated, res)
}

func (h *Handler) AdminDeleteProject(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.svc.DeleteProject(r.Context(), id); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (h *Handler) AdminCreateTeamMember(w http.ResponseWriter, r *http.Request) {
	var in service.TeamMemberInput
	if err := decodeJSON(w, r, &in); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	res, err := h.svc.CreateTeamMember(r.Context(), in)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusCreated, res)
}

func (h *Handler) AdminDeleteTeamMember(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.svc.DeleteTeamMember(r.Context(), id); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (h *Handler) AdminCreateFAQ(w http.ResponseWriter, r *http.Request) {
	var in service.FAQInput
	if err := decodeJSON(w, r, &in); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	res, err := h.svc.CreateFAQ(r.Context(), in)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusCreated, res)
}

func (h *Handler) AdminDeleteFAQ(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.svc.DeleteFAQ(r.Context(), id); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (h *Handler) AdminListSubscribers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	items, err := h.svc.ListSubscribers(r.Context(), limit, offset)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"subscribers": items})
}

type assignInquiryRequest struct {
	AssignedTo string `json:"assigned_to"`
}

func (h *Handler) AdminAssignInquiry(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req assignInquiryRequest
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	inq, err := h.svc.AssignInquiry(r.Context(), id, req.AssignedTo, observability.ActorIDFromContext(r.Context()), clientIP(r), r.UserAgent())
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, inq)
}

type updateUserRequest struct {
	Role     string `json:"role"`
	IsActive bool   `json:"is_active"`
}

func (h *Handler) AdminUpdateUser(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req updateUserRequest
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	u, err := h.svc.UpdateUserStatusAndRole(r.Context(), id, service.RoleFromString(req.Role), req.IsActive)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, u)
}

func (h *Handler) AdminListProjects(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListAllProjects(r.Context())
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"projects": items})
}

func (h *Handler) AdminUpdateProject(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var in service.ProjectInput
	if err := decodeJSON(w, r, &in); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	res, err := h.svc.UpdateProject(r.Context(), id, in)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) AdminListTeam(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListAllTeam(r.Context())
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"team": items})
}

func (h *Handler) AdminUpdateTeamMember(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var in service.TeamMemberInput
	if err := decodeJSON(w, r, &in); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	res, err := h.svc.UpdateTeamMember(r.Context(), id, in)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) AdminListFAQs(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListAllFAQs(r.Context())
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"faqs": items})
}

func (h *Handler) AdminUpdateFAQ(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var in service.FAQInput
	if err := decodeJSON(w, r, &in); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	res, err := h.svc.UpdateFAQ(r.Context(), id, in)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}
