package httptransport

import (
	"encoding/json"
	"net/http"

	"github.com/0906TechConsult/backend/internal/observability"
	"github.com/0906TechConsult/backend/internal/service"
	"github.com/go-chi/chi/v5"
)

// PublicBootstrap returns aggregated public CMS content.
func (h *Handler) PublicBootstrap(w http.ResponseWriter, r *http.Request) {
	data, err := h.svc.GetPublicBootstrap(r.Context())
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, data)
}

// ListProjects returns published case studies.
func (h *Handler) ListProjects(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListProjects(r.Context())
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"projects": items})
}

// GetProjectBySlug returns a published case study by slug.
func (h *Handler) GetProjectBySlug(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	item, err := h.svc.GetProjectBySlug(r.Context(), slug)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, item)
}

// ListTeam returns published team members.
func (h *Handler) ListTeam(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListTeam(r.Context())
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"team": items})
}

// ListFAQs returns published FAQs.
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

// Subscribe registers a newsletter or investor update subscriber.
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

// AdminGetSiteSettings returns all site configuration settings for the admin portal.
func (h *Handler) AdminGetSiteSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := h.svc.GetSiteSettings(r.Context())
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"settings": settings})
}

// AdminUpsertSiteSetting creates or updates a site setting by key.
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
	h.svc.RecordAdminAudit(
		r.Context(),
		observability.ActorIDFromContext(r.Context()),
		"site_setting.updated",
		"site_setting",
		res.Key,
		clientIP(r),
		r.UserAgent(),
		map[string]any{"key": res.Key},
	)
	WriteJSON(w, http.StatusOK, res)
}

// AdminCreateProject creates a new case study project.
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

// AdminDeleteProject deletes a case study project.
func (h *Handler) AdminDeleteProject(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.svc.DeleteProject(r.Context(), id); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// AdminCreateTeamMember creates a team member profile.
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

// AdminDeleteTeamMember deletes a team member profile.
func (h *Handler) AdminDeleteTeamMember(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.svc.DeleteTeamMember(r.Context(), id); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// AdminCreateFAQ creates an FAQ item.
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

// AdminDeleteFAQ deletes an FAQ item.
func (h *Handler) AdminDeleteFAQ(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.svc.DeleteFAQ(r.Context(), id); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// AdminListSubscribers returns paginated subscribers.
func (h *Handler) AdminListSubscribers(w http.ResponseWriter, r *http.Request) {
	limit, offset := parsePagination(r)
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

// AdminAssignInquiry assigns an inquiry to a staff or partner user.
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

// AdminUpdateUser updates a user's RBAC role and active state.
func (h *Handler) AdminUpdateUser(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req updateUserRequest
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	u, err := h.svc.UpdateUserStatusAndRole(r.Context(), observability.ActorIDFromContext(r.Context()), id, service.RoleFromString(req.Role), req.IsActive)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, u)
}

// AdminListProjects returns all projects (published and draft).
func (h *Handler) AdminListProjects(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListAllProjects(r.Context())
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"projects": items})
}

// AdminUpdateProject updates a case study project.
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

// AdminListTeam returns all team members (published and draft).
func (h *Handler) AdminListTeam(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListAllTeam(r.Context())
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"team": items})
}

// AdminUpdateTeamMember updates a team member profile.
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

// AdminListFAQs returns all FAQ items (published and draft).
func (h *Handler) AdminListFAQs(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListAllFAQs(r.Context())
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"faqs": items})
}

// AdminUpdateFAQ updates an FAQ item.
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
