package httptransport

import (
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/0906TechConsult/backend/internal/observability"
	"github.com/0906TechConsult/backend/internal/service"
	"github.com/go-chi/chi/v5"
)

// MonitorEventWebhook ingests HMAC-signed events from the standalone Monitor microservice.
func (h *Handler) MonitorEventWebhook(w http.ResponseWriter, r *http.Request) {
	rawBody, err := io.ReadAll(io.LimitReader(r.Body, maxJSONBodyBytes))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	sig := r.Header.Get("X-Monitor-Signature")
	ts := r.Header.Get("X-Monitor-Timestamp")
	if !h.svc.VerifyMonitorSignature(sig, ts, rawBody) {
		WriteError(w, r, h.log, domain.NewUnauthorizedError("invalid monitor signature"))
		return
	}

	var in service.MonitorEventInput
	if err := json.Unmarshal(rawBody, &in); err != nil {
		WriteError(w, r, h.log, domain.NewValidationError("malformed monitor payload", nil))
		return
	}
	if err := h.svc.HandleMonitorEvent(r.Context(), in); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{"status": "processed"})
}

// PaystackWebhook verifies x-paystack-signature and syncs subscription/invoice state.
func (h *Handler) PaystackWebhook(w http.ResponseWriter, r *http.Request) {
	rawBody, err := io.ReadAll(io.LimitReader(r.Body, maxJSONBodyBytes))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if !h.svc.VerifyPaystackSignature(r.Header.Get("x-paystack-signature"), rawBody) {
		WriteError(w, r, h.log, domain.NewUnauthorizedError("invalid paystack signature"))
		return
	}
	if err := h.svc.HandlePaystackWebhook(r.Context(), rawBody); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// StripeWebhook verifies Stripe-Signature and syncs subscription/invoice state.
func (h *Handler) StripeWebhook(w http.ResponseWriter, r *http.Request) {
	rawBody, err := io.ReadAll(io.LimitReader(r.Body, maxJSONBodyBytes))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if !h.svc.VerifyStripeSignature(r.Header.Get("Stripe-Signature"), rawBody) {
		WriteError(w, r, h.log, domain.NewUnauthorizedError("invalid stripe signature"))
		return
	}
	if err := h.svc.HandleStripeWebhook(r.Context(), rawBody); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// GetClientPortalStatus serves the plain-English Client Transparency Portal.
func (h *Handler) GetClientPortalStatus(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	res, err := h.svc.GetClientPortalStatus(r.Context(), token)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

// AdminListPlatforms returns all managed client platforms.
func (h *Handler) AdminListPlatforms(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListManagedPlatforms(r.Context())
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"platforms": items})
}

// AdminCreatePlatform registers a new managed client platform.
func (h *Handler) AdminCreatePlatform(w http.ResponseWriter, r *http.Request) {
	var in service.CreatePlatformInput
	if err := decodeJSON(w, r, &in); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	res, err := h.svc.CreateManagedPlatform(r.Context(), in)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusCreated, res)
}

// AdminListPlans returns all subscription plans.
func (h *Handler) AdminListPlans(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListSubscriptionPlans(r.Context())
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"plans": items})
}

// AdminCreatePlan creates a new subscription plan.
func (h *Handler) AdminCreatePlan(w http.ResponseWriter, r *http.Request) {
	var in service.CreatePlanInput
	if err := decodeJSON(w, r, &in); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	res, err := h.svc.CreateSubscriptionPlan(r.Context(), in)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusCreated, res)
}

// AdminListSubscriptions returns all client subscriptions.
func (h *Handler) AdminListSubscriptions(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListClientSubscriptions(r.Context())
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"subscriptions": items})
}

// AdminCreateSubscription creates a new client subscription.
func (h *Handler) AdminCreateSubscription(w http.ResponseWriter, r *http.Request) {
	var in service.CreateSubscriptionInput
	if err := decodeJSON(w, r, &in); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	res, err := h.svc.CreateClientSubscription(r.Context(), in)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusCreated, res)
}

// AdminListIncidents returns incident tickets filtered by platform or status.
func (h *Handler) AdminListIncidents(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	items, err := h.svc.ListIncidentTickets(r.Context(), q.Get("platform_id"), q.Get("status"))
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"incidents": items})
}

// AdminCreateWorkLog records a manual behind-the-scenes engineering work log entry.
func (h *Handler) AdminCreateWorkLog(w http.ResponseWriter, r *http.Request) {
	var in service.CreateWorkLogInput
	if err := decodeJSON(w, r, &in); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	res, err := h.svc.CreateWorkLog(r.Context(), in, observability.ActorIDFromContext(r.Context()))
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusCreated, res)
}

type generateReportRequest struct {
	PlatformID  string `json:"platform_id"`
	ClientEmail string `json:"client_email"`
	PeriodStart string `json:"period_start"` // YYYY-MM-DD
	PeriodEnd   string `json:"period_end"`   // YYYY-MM-DD
	SendEmail   bool   `json:"send_email"`
}

// AdminGenerateReport builds and stores a plain-English client accountability report PDF.
func (h *Handler) AdminGenerateReport(w http.ResponseWriter, r *http.Request) {
	var req generateReportRequest
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	end := time.Now().UTC()
	start := end.AddDate(0, 0, -30)
	if req.PeriodStart != "" {
		if parsed, err := time.Parse("2006-01-02", req.PeriodStart); err == nil {
			start = parsed
		}
	}
	if req.PeriodEnd != "" {
		if parsed, err := time.Parse("2006-01-02", req.PeriodEnd); err == nil {
			end = parsed
		}
	}
	res, err := h.svc.GenerateClientReport(r.Context(), req.PlatformID, req.ClientEmail, start, end, req.SendEmail)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusCreated, res)
}

// AdminDownloadReport returns a presigned S3 download URL for a generated client report PDF.
func (h *Handler) AdminDownloadReport(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	url, err := h.svc.GetClientReportDownloadURL(r.Context(), id)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{"download_url": url})
}
