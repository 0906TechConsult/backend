package httptransport

import (
	"net/http"
	"strings"

	"github.com/0906TechConsult/backend/internal/observability"
	"github.com/0906TechConsult/backend/internal/repository/postgres"
	"github.com/go-chi/chi/v5"
)

func (h *Handler) PublicListTestimonials(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListTestimonials(r.Context(), "approved", 50)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"testimonials": items})
}

func (h *Handler) PublicSubmitTestimonial(w http.ResponseWriter, r *http.Request) {
	var in postgres.ClientTestimonial
	if err := decodeJSON(w, r, &in); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	if err := h.svc.SubmitTestimonial(r.Context(), &in); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusCreated, in)
}

func (h *Handler) AdminListTestimonials(w http.ResponseWriter, r *http.Request) {
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	items, err := h.svc.ListTestimonials(r.Context(), status, 100)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"testimonials": items})
}

type updateTestimonialStatusReq struct {
	Status string `json:"status"`
}

func (h *Handler) AdminUpdateTestimonialStatus(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req updateTestimonialStatusReq
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	if err := h.svc.UpdateTestimonialStatus(r.Context(), id, strings.TrimSpace(req.Status)); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	h.svc.RecordAdminAudit(r.Context(), observability.ActorIDFromContext(r.Context()), "testimonial.status_updated", "client_testimonial", id, clientIP(r), r.UserAgent(), map[string]any{"status": req.Status})
	WriteJSON(w, http.StatusOK, map[string]string{"id": id, "status": req.Status})
}
