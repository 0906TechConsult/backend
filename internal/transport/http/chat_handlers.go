package httptransport

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/0906TechConsult/backend/internal/observability"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// StartChatSession creates or resumes a public visitor support session.
func (h *Handler) StartChatSession(w http.ResponseWriter, r *http.Request) {
	var body struct {
		VisitorToken string `json:"visitor_token"`
		Topic        string `json:"topic"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, maxJSONBodyBytes)).Decode(&body)

	detail, err := h.svc.StartOrResumeChatSession(r.Context(), body.VisitorToken, body.Topic)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, detail)
}

// SendChatMessage handles incoming visitor chat messages and automated concierge responses.
func (h *Handler) SendChatMessage(w http.ResponseWriter, r *http.Request) {
	var body struct {
		VisitorToken string `json:"visitor_token"`
		Body         string `json:"body"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, maxJSONBodyBytes)).Decode(&body); err != nil {
		WriteError(w, r, h.log, domain.NewValidationError("invalid JSON payload", nil))
		return
	}

	detail, err := h.svc.SendVisitorChatMessage(r.Context(), body.VisitorToken, body.Body)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, detail)
}

// EscalateChat captures visitor contact details and moves the session into the live agent queue.
func (h *Handler) EscalateChat(w http.ResponseWriter, r *http.Request) {
	var body struct {
		VisitorToken string `json:"visitor_token"`
		Name         string `json:"name"`
		Email        string `json:"email"`
		Phone        string `json:"phone"`
		Company      string `json:"company"`
		Topic        string `json:"topic"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, maxJSONBodyBytes)).Decode(&body); err != nil {
		WriteError(w, r, h.log, domain.NewValidationError("invalid JSON payload", nil))
		return
	}

	detail, err := h.svc.EscalateChatToLiveSupport(
		r.Context(),
		body.VisitorToken,
		body.Name,
		body.Email,
		body.Phone,
		body.Company,
		body.Topic,
	)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, detail)
}

// StreamChatVisitor streams real-time SSE events for a visitor's chat session.
func (h *Handler) StreamChatVisitor(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(r.URL.Query().Get("token"))
	if token == "" {
		WriteError(w, r, h.log, domain.NewValidationError("token query parameter is required", nil))
		return
	}

	ch, unsub, _, err := h.svc.SubscribeChatConversation(r.Context(), token)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	defer unsub()

	serveSSE(w, r, ch)
}

// WhatsAppWebhookVerify handles Meta WhatsApp Cloud API webhook verification challenges.
func (h *Handler) WhatsAppWebhookVerify(w http.ResponseWriter, r *http.Request) {
	mode := r.URL.Query().Get("hub.mode")
	verifyToken := r.URL.Query().Get("hub.verify_token")
	challenge := r.URL.Query().Get("hub.challenge")

	expected := strings.TrimSpace(h.cfgWhatsAppVerifyToken())
	if mode == "subscribe" && expected != "" && verifyToken == expected {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(challenge))
		return
	}
	w.WriteHeader(http.StatusForbidden)
}

// WhatsAppWebhookReceive verifies X-Hub-Signature-256 and ingests inbound WhatsApp messages.
func (h *Handler) WhatsAppWebhookReceive(w http.ResponseWriter, r *http.Request) {
	rawBody, err := io.ReadAll(io.LimitReader(r.Body, maxJSONBodyBytes))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	sig := r.Header.Get("X-Hub-Signature-256")
	if !h.svc.VerifyWhatsAppSignature(sig, rawBody) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	if err := h.svc.HandleWhatsAppWebhook(r.Context(), rawBody); err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{"status": "received"})
}

// AdminListChatConversations returns conversations for the Admin Portal Live Support inbox.
func (h *Handler) AdminListChatConversations(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	channel := r.URL.Query().Get("channel")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))

	items, err := h.svc.AdminListChatConversations(r.Context(), status, channel, limit)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, items)
}

// AdminGetChatConversation returns a single conversation and its full message history.
func (h *Handler) AdminGetChatConversation(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, r, h.log, domain.NewValidationError("invalid conversation id", nil))
		return
	}

	detail, err := h.svc.AdminGetChatThread(r.Context(), id)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, detail)
}

// AdminReplyChat sends an agent reply to a web visitor or WhatsApp customer.
func (h *Handler) AdminReplyChat(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, r, h.log, domain.NewValidationError("invalid conversation id", nil))
		return
	}

	var body struct {
		Body string `json:"body"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, maxJSONBodyBytes)).Decode(&body); err != nil {
		WriteError(w, r, h.log, domain.NewValidationError("invalid JSON payload", nil))
		return
	}

	actorID := observability.ActorIDFromContext(r.Context())
	adminID, _ := uuid.Parse(actorID)

	detail, err := h.svc.AdminReplyChat(r.Context(), id, adminID, "0906 Support", body.Body)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, detail)
}

// AdminUpdateChatStatus updates a conversation's lifecycle status.
func (h *Handler) AdminUpdateChatStatus(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, r, h.log, domain.NewValidationError("invalid conversation id", nil))
		return
	}

	var body struct {
		Status domain.ChatStatus `json:"status"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, maxJSONBodyBytes)).Decode(&body); err != nil {
		WriteError(w, r, h.log, domain.NewValidationError("invalid JSON payload", nil))
		return
	}

	actorID := observability.ActorIDFromContext(r.Context())
	var adminID *uuid.UUID
	if parsed, err := uuid.Parse(actorID); err == nil {
		adminID = &parsed
	}

	conv, err := h.svc.AdminUpdateChatStatus(r.Context(), id, body.Status, adminID)
	if err != nil {
		WriteError(w, r, h.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, conv)
}

// AdminStreamChat streams live inbox updates over SSE to authenticated portal agents.
func (h *Handler) AdminStreamChat(w http.ResponseWriter, r *http.Request) {
	ch, unsub := h.svc.SubscribeAdminChat()
	defer unsub()

	serveSSE(w, r, ch)
}

func (h *Handler) cfgWhatsAppVerifyToken() string {
	return h.svc.WhatsAppVerifyToken()
}

func serveSSE[T any](w http.ResponseWriter, r *http.Request, ch <-chan T) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	_, _ = fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()

	heartbeat := time.NewTicker(20 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-heartbeat.C:
			_, _ = fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		case ev, open := <-ch:
			if !open {
				return
			}
			b, err := json.Marshal(ev)
			if err != nil {
				continue
			}
			_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
			flusher.Flush()
		}
	}
}
