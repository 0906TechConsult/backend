package httptransport

import (
	"net/http"

	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/0906TechConsult/backend/internal/observability"
	"github.com/0906TechConsult/backend/internal/service"
	"github.com/go-chi/chi/v5"
)

// SubmitOnboarding handles public client onboarding registrations.
func (h *Handler) SubmitOnboarding(w http.ResponseWriter, r *http.Request) {
	var in service.CreateOnboardingInput
	if err := decodeJSON(w, r, &in); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	res, err := h.svc.SubmitOnboarding(r.Context(), in)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusCreated, res)
}

// ResolveOnboardingInvite resolves an onboarding invite token for pre-filling the form.
func (h *Handler) ResolveOnboardingInvite(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	inv, err := h.svc.ResolveOnboardingInvite(r.Context(), token)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, inv)
}

// AdminListOnboardings returns paginated client onboarding registrations.
func (h *Handler) AdminListOnboardings(w http.ResponseWriter, r *http.Request) {
	limit, offset := parsePagination(r)
	status := r.URL.Query().Get("status")
	items, err := h.svc.ListClientOnboardings(r.Context(), status, limit, offset)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"onboardings": items})
}

// AdminCreateOnboarding creates a client onboarding record from the admin portal.
func (h *Handler) AdminCreateOnboarding(w http.ResponseWriter, r *http.Request) {
	var in service.CreateOnboardingInput
	if err := decodeJSON(w, r, &in); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	res, err := h.svc.SubmitOnboarding(r.Context(), in)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusCreated, res)
}

type updateOnboardingStatusReq struct {
	Status domain.OnboardingStatus `json:"status"`
}

// AdminUpdateOnboardingStatus updates a client onboarding status.
func (h *Handler) AdminUpdateOnboardingStatus(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req updateOnboardingStatusReq
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	res, err := h.svc.UpdateOnboardingStatus(r.Context(), id, req.Status)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	h.svc.RecordAdminAudit(r.Context(), observability.ActorIDFromContext(r.Context()), "onboarding.status_updated", "client_onboarding", id, clientIP(r), r.UserAgent(), map[string]any{"status": req.Status})
	WriteJSON(w, http.StatusOK, res)
}

// AdminDeleteOnboarding permanently removes a client onboarding record.
func (h *Handler) AdminDeleteOnboarding(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.svc.DeleteClientOnboarding(r.Context(), id); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	h.svc.RecordAdminAudit(r.Context(), observability.ActorIDFromContext(r.Context()), "onboarding.deleted", "client_onboarding", id, clientIP(r), r.UserAgent(), nil)
	WriteJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// AdminCreateOnboardingInvite generates a client onboarding invite link.
func (h *Handler) AdminCreateOnboardingInvite(w http.ResponseWriter, r *http.Request) {
	var in service.CreateInviteInput
	if err := decodeJSON(w, r, &in); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	actorID := observability.ActorIDFromContext(r.Context())
	inv, err := h.svc.CreateOnboardingInvite(r.Context(), in, actorID)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusCreated, inv)
}

// AdminListOnboardingInvites returns paginated onboarding invite tokens.
func (h *Handler) AdminListOnboardingInvites(w http.ResponseWriter, r *http.Request) {
	limit, offset := parsePagination(r)
	items, err := h.svc.ListOnboardingInvites(r.Context(), limit, offset)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"invites": items})
}

// AdminSendEmailCampaign queues a bulk email campaign for async outbox delivery.
func (h *Handler) AdminSendEmailCampaign(w http.ResponseWriter, r *http.Request) {
	var in service.SendCampaignInput
	if err := decodeJSON(w, r, &in); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	actorID := observability.ActorIDFromContext(r.Context())
	res, err := h.svc.SendEmailCampaign(r.Context(), in, actorID)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	h.svc.RecordAdminAudit(r.Context(), actorID, "campaign.queued", "email_campaign", res.ID, clientIP(r), r.UserAgent(), map[string]any{"subject": res.Subject, "segment": res.AudienceSegment})
	WriteJSON(w, http.StatusAccepted, res)
}

// AdminSendTestCampaignEmail sends a single preview email before dispatching a campaign.
func (h *Handler) AdminSendTestCampaignEmail(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ToEmail string                    `json:"to_email"`
		Draft   service.SendCampaignInput `json:"draft"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	if err := h.svc.SendTestCampaignEmail(r.Context(), body.ToEmail, body.Draft); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{"status": "sent"})
}

// AdminBulkImportSubscribers imports validated CSV/manual contacts into subscribers.
func (h *Handler) AdminBulkImportSubscribers(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Emails         []string `json:"emails"`
		SubscriberType string   `json:"subscriber_type"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	imported, skipped, err := h.svc.BulkImportSubscribers(r.Context(), body.Emails, body.SubscriberType)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]int{
		"imported": imported,
		"skipped":  skipped,
	})
}

// AdminListEmailCampaigns returns paginated email campaigns.
func (h *Handler) AdminListEmailCampaigns(w http.ResponseWriter, r *http.Request) {
	limit, offset := parsePagination(r)
	items, err := h.svc.ListEmailCampaigns(r.Context(), limit, offset)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"campaigns": items})
}

// AdminListFinancials returns paginated financial invoice records.
func (h *Handler) AdminListFinancials(w http.ResponseWriter, r *http.Request) {
	limit, offset := parsePagination(r)
	status := r.URL.Query().Get("status")
	items, err := h.svc.ListFinancialRecords(r.Context(), status, limit, offset)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"financials": items})
}

// AdminCreateFinancial creates a new invoice record.
func (h *Handler) AdminCreateFinancial(w http.ResponseWriter, r *http.Request) {
	var in service.CreateFinancialInput
	if err := decodeJSON(w, r, &in); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	res, err := h.svc.CreateFinancialRecord(r.Context(), in)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	h.svc.RecordAdminAudit(r.Context(), observability.ActorIDFromContext(r.Context()), "financial.created", "financial_record", res.ID, clientIP(r), r.UserAgent(), map[string]any{"invoice_number": res.InvoiceNumber, "amount_cents": res.AmountCents, "currency": res.Currency})
	WriteJSON(w, http.StatusCreated, res)
}

type updateFinancialStatusReq struct {
	Status domain.FinancialStatus `json:"status"`
}

// AdminUpdateFinancialStatus updates an invoice payment status.
func (h *Handler) AdminUpdateFinancialStatus(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req updateFinancialStatusReq
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	res, err := h.svc.UpdateFinancialStatus(r.Context(), id, req.Status)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	h.svc.RecordAdminAudit(r.Context(), observability.ActorIDFromContext(r.Context()), "financial.status_updated", "financial_record", id, clientIP(r), r.UserAgent(), map[string]any{"status": req.Status})
	WriteJSON(w, http.StatusOK, res)
}
