package service

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/google/uuid"
)

// ChatEvent is broadcast over SSE to connected visitor widgets and admin inbox clients.
type ChatEvent struct {
	Type           string                   `json:"type"`
	ConversationID string                   `json:"conversation_id"`
	Message        *domain.ChatMessage      `json:"message,omitempty"`
	Status         domain.ChatStatus        `json:"status,omitempty"`
	Conversation   *domain.ChatConversation `json:"conversation,omitempty"`
}

// chatBroker manages real-time in-memory SSE subscriptions per conversation and for the admin inbox.
type chatBroker struct {
	mu         sync.RWMutex
	convSubs   map[string]map[chan ChatEvent]struct{}
	adminInbox map[chan ChatEvent]struct{}
}

var defaultChatBroker = &chatBroker{
	convSubs:   make(map[string]map[chan ChatEvent]struct{}),
	adminInbox: make(map[chan ChatEvent]struct{}),
}

func (b *chatBroker) subscribeConversation(convID string) (chan ChatEvent, func()) {
	ch := make(chan ChatEvent, 16)
	b.mu.Lock()
	if b.convSubs[convID] == nil {
		b.convSubs[convID] = make(map[chan ChatEvent]struct{})
	}
	b.convSubs[convID][ch] = struct{}{}
	b.mu.Unlock()

	return ch, func() {
		b.mu.Lock()
		if subs, ok := b.convSubs[convID]; ok {
			delete(subs, ch)
			if len(subs) == 0 {
				delete(b.convSubs, convID)
			}
		}
		close(ch)
		b.mu.Unlock()
	}
}

func (b *chatBroker) subscribeAdmin() (chan ChatEvent, func()) {
	ch := make(chan ChatEvent, 32)
	b.mu.Lock()
	b.adminInbox[ch] = struct{}{}
	b.mu.Unlock()

	return ch, func() {
		b.mu.Lock()
		delete(b.adminInbox, ch)
		close(ch)
		b.mu.Unlock()
	}
}

func (b *chatBroker) publish(ev ChatEvent) {
	b.mu.RLock()
	if subs, ok := b.convSubs[ev.ConversationID]; ok {
		for ch := range subs {
			select {
			case ch <- ev:
			default:
			}
		}
	}
	for ch := range b.adminInbox {
		select {
		case ch <- ev:
		default:
		}
	}
	b.mu.RUnlock()
}

// WhatsAppVerifyToken returns the configured Meta webhook verification token.
func (s *AppService) WhatsAppVerifyToken() string {
	return s.cfg.WhatsApp.WebhookVerifyToken
}

// SubscribeChatConversation returns a live event channel for a visitor's conversation.
func (s *AppService) SubscribeChatConversation(ctx context.Context, visitorToken string) (<-chan ChatEvent, func(), *domain.ChatThreadDetail, error) {
	conv, err := s.store.GetChatConversationByToken(ctx, strings.TrimSpace(visitorToken))
	if err != nil {
		return nil, nil, nil, err
	}
	msgs, err := s.store.ListChatMessages(ctx, conv.ID)
	if err != nil {
		return nil, nil, nil, err
	}
	ch, unsub := defaultChatBroker.subscribeConversation(conv.ID.String())
	return ch, unsub, &domain.ChatThreadDetail{Conversation: conv, Messages: msgs}, nil
}

// SubscribeAdminChat returns a live event channel for the Admin Portal Live Support inbox.
func (s *AppService) SubscribeAdminChat() (<-chan ChatEvent, func()) {
	return defaultChatBroker.subscribeAdmin()
}

// StartOrResumeChatSession creates a new visitor support thread or resumes an existing one by token.
func (s *AppService) StartOrResumeChatSession(ctx context.Context, visitorToken, topic string) (*domain.ChatThreadDetail, error) {
	token := strings.TrimSpace(visitorToken)
	if token != "" {
		conv, err := s.store.GetChatConversationByToken(ctx, token)
		if err == nil {
			msgs, err := s.store.ListChatMessages(ctx, conv.ID)
			if err != nil {
				return nil, err
			}
			return &domain.ChatThreadDetail{Conversation: conv, Messages: msgs}, nil
		}
	}

	newToken, err := generateRandomHex(24)
	if err != nil {
		return nil, fmt.Errorf("generate visitor token: %w", err)
	}

	conv := &domain.ChatConversation{
		VisitorToken: newToken,
		Channel:      domain.ChatChannelWeb,
		Topic:        strings.TrimSpace(topic),
		Status:       domain.ChatStatusBot,
	}
	if err := s.store.CreateChatConversation(ctx, conv); err != nil {
		return nil, err
	}

	welcome := &domain.ChatMessage{
		ConversationID: conv.ID,
		SenderType:     domain.ChatSenderBot,
		SenderName:     "0906 Concierge",
		Body:           "Welcome to 0906 Technologies. Ask about websites, portals, standalone mobile apps, workflow automation, or connect with our live team directly.",
	}
	if _, err := s.store.AppendChatMessage(ctx, welcome); err != nil {
		return nil, err
	}

	defaultChatBroker.publish(ChatEvent{
		Type:           "conversation_started",
		ConversationID: conv.ID.String(),
		Conversation:   conv,
		Message:        welcome,
		Status:         conv.Status,
	})

	return &domain.ChatThreadDetail{
		Conversation: conv,
		Messages:     []domain.ChatMessage{*welcome},
	}, nil
}

// SendVisitorChatMessage persists a visitor message and triggers the Automated Concierge when in bot mode.
func (s *AppService) SendVisitorChatMessage(ctx context.Context, visitorToken, body string) (*domain.ChatThreadDetail, error) {
	token := strings.TrimSpace(visitorToken)
	msgBody := strings.TrimSpace(body)
	if token == "" || msgBody == "" {
		return nil, domain.NewValidationError("visitor_token and body are required", nil)
	}

	conv, err := s.store.GetChatConversationByToken(ctx, token)
	if err != nil {
		return nil, err
	}

	visitorMsg := &domain.ChatMessage{
		ConversationID: conv.ID,
		SenderType:     domain.ChatSenderVisitor,
		SenderName:     firstNonEmpty(conv.VisitorName, "Visitor"),
		Body:           msgBody,
	}
	if _, err := s.store.AppendChatMessage(ctx, visitorMsg); err != nil {
		return nil, err
	}
	defaultChatBroker.publish(ChatEvent{
		Type:           "message",
		ConversationID: conv.ID.String(),
		Message:        visitorMsg,
		Status:         conv.Status,
	})

	// Automated Concierge responds while thread is in bot mode
	if conv.Status == domain.ChatStatusBot {
		replyText, shouldSuggestEscalation := generateAutomatedConciergeReply(msgBody)
		metaBytes, _ := json.Marshal(map[string]any{"suggest_escalation": shouldSuggestEscalation})
		botMsg := &domain.ChatMessage{
			ConversationID: conv.ID,
			SenderType:     domain.ChatSenderBot,
			SenderName:     "0906 Concierge",
			Body:           replyText,
			Metadata:       metaBytes,
		}
		if _, err := s.store.AppendChatMessage(ctx, botMsg); err != nil {
			return nil, err
		}
		defaultChatBroker.publish(ChatEvent{
			Type:           "message",
			ConversationID: conv.ID.String(),
			Message:        botMsg,
			Status:         conv.Status,
		})
	}

	msgs, err := s.store.ListChatMessages(ctx, conv.ID)
	if err != nil {
		return nil, err
	}
	return &domain.ChatThreadDetail{Conversation: conv, Messages: msgs}, nil
}

// EscalateChatToLiveSupport updates contact info and moves the thread into the live agent queue.
func (s *AppService) EscalateChatToLiveSupport(
	ctx context.Context,
	visitorToken, name, email, phone, company, topic string,
) (*domain.ChatThreadDetail, error) {
	conv, err := s.store.GetChatConversationByToken(ctx, strings.TrimSpace(visitorToken))
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(name) == "" || (strings.TrimSpace(email) == "" && strings.TrimSpace(phone) == "") {
		return nil, domain.NewValidationError("name and either email or phone/WhatsApp number are required", nil)
	}

	if err := s.store.UpdateChatConversationContactAndStatus(
		ctx,
		conv.ID,
		strings.TrimSpace(name),
		strings.TrimSpace(email),
		strings.TrimSpace(phone),
		strings.TrimSpace(company),
		strings.TrimSpace(topic),
		domain.ChatStatusOpen,
		nil,
	); err != nil {
		return nil, err
	}

	sysMsg := &domain.ChatMessage{
		ConversationID: conv.ID,
		SenderType:     domain.ChatSenderSystem,
		SenderName:     "0906 Live Desk",
		Body:           fmt.Sprintf("Connected %s to Live Support. Our team has been notified and will reply here shortly.", strings.TrimSpace(name)),
	}
	if _, err := s.store.AppendChatMessage(ctx, sysMsg); err != nil {
		return nil, err
	}

	updatedConv, err := s.store.GetChatConversationByID(ctx, conv.ID)
	if err != nil {
		return nil, err
	}
	msgs, err := s.store.ListChatMessages(ctx, conv.ID)
	if err != nil {
		return nil, err
	}

	defaultChatBroker.publish(ChatEvent{
		Type:           "escalated",
		ConversationID: conv.ID.String(),
		Conversation:   updatedConv,
		Message:        sysMsg,
		Status:         updatedConv.Status,
	})

	return &domain.ChatThreadDetail{Conversation: updatedConv, Messages: msgs}, nil
}

// AdminListChatConversations lists support threads for the Admin Portal Live Support inbox.
func (s *AppService) AdminListChatConversations(ctx context.Context, statusFilter, channelFilter string, limit int) ([]domain.ChatConversation, error) {
	return s.store.ListChatConversations(ctx, statusFilter, channelFilter, limit)
}

// AdminGetChatThread fetches a single conversation and its full transcript.
func (s *AppService) AdminGetChatThread(ctx context.Context, id uuid.UUID) (*domain.ChatThreadDetail, error) {
	conv, err := s.store.GetChatConversationByID(ctx, id)
	if err != nil {
		return nil, err
	}
	conv.VisitorToken = ""
	msgs, err := s.store.ListChatMessages(ctx, id)
	if err != nil {
		return nil, err
	}
	return &domain.ChatThreadDetail{Conversation: conv, Messages: msgs}, nil
}

// AdminReplyChat sends an agent reply over Web SSE and, for WhatsApp threads, dispatches via Meta Cloud API.
func (s *AppService) AdminReplyChat(
	ctx context.Context,
	convID uuid.UUID,
	adminID uuid.UUID,
	adminName string,
	body string,
) (*domain.ChatThreadDetail, error) {
	msgBody := strings.TrimSpace(body)
	if msgBody == "" {
		return nil, domain.NewValidationError("reply message body is required", nil)
	}

	conv, err := s.store.GetChatConversationByID(ctx, convID)
	if err != nil {
		return nil, err
	}

	var externalID string
	if conv.Channel == domain.ChatChannelWhatsApp && conv.WhatsAppWAID != "" && s.cfg.WhatsApp.IsConfigured() {
		waID, err := s.sendWhatsAppText(ctx, conv.WhatsAppWAID, msgBody)
		if err != nil {
			return nil, fmt.Errorf("send whatsapp message: %w", err)
		}
		externalID = waID
	}

	if err := s.store.UpdateChatConversationContactAndStatus(
		ctx, conv.ID, "", "", "", "", "", domain.ChatStatusAssigned, &adminID,
	); err != nil {
		return nil, err
	}

	agentMsg := &domain.ChatMessage{
		ConversationID:    conv.ID,
		SenderType:        domain.ChatSenderAgent,
		SenderName:        firstNonEmpty(adminName, "0906 Support"),
		Body:              msgBody,
		ExternalMessageID: externalID,
	}
	if _, err := s.store.AppendChatMessage(ctx, agentMsg); err != nil {
		return nil, err
	}

	updatedConv, _ := s.store.GetChatConversationByID(ctx, conv.ID)
	if updatedConv != nil {
		updatedConv.VisitorToken = ""
	}
	msgs, err := s.store.ListChatMessages(ctx, conv.ID)
	if err != nil {
		return nil, err
	}

	defaultChatBroker.publish(ChatEvent{
		Type:           "message",
		ConversationID: conv.ID.String(),
		Conversation:   updatedConv,
		Message:        agentMsg,
		Status:         domain.ChatStatusAssigned,
	})

	return &domain.ChatThreadDetail{Conversation: updatedConv, Messages: msgs}, nil
}

// AdminUpdateChatStatus updates a conversation's lifecycle status (open, assigned, resolved).
func (s *AppService) AdminUpdateChatStatus(ctx context.Context, convID uuid.UUID, status domain.ChatStatus, adminID *uuid.UUID) (*domain.ChatConversation, error) {
	switch status {
	case domain.ChatStatusBot, domain.ChatStatusOpen, domain.ChatStatusAssigned, domain.ChatStatusResolved:
	default:
		return nil, domain.NewValidationError("invalid chat status", nil)
	}
	if err := s.store.UpdateChatConversationContactAndStatus(ctx, convID, "", "", "", "", "", status, adminID); err != nil {
		return nil, err
	}
	conv, err := s.store.GetChatConversationByID(ctx, convID)
	if err != nil {
		return nil, err
	}
	conv.VisitorToken = ""
	defaultChatBroker.publish(ChatEvent{
		Type:           "status_changed",
		ConversationID: conv.ID.String(),
		Conversation:   conv,
		Status:         conv.Status,
	})
	return conv, nil
}

// VerifyWhatsAppSignature validates Meta's X-Hub-Signature-256 header when WHATSAPP_APP_SECRET is set.
func (s *AppService) VerifyWhatsAppSignature(signatureHeader string, rawBody []byte) bool {
	secret := strings.TrimSpace(s.cfg.WhatsApp.AppSecret)
	if secret == "" {
		return true
	}
	const prefix = "sha256="
	if !strings.HasPrefix(signatureHeader, prefix) {
		return false
	}
	sigBytes, err := hex.DecodeString(strings.TrimPrefix(signatureHeader, prefix))
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(rawBody)
	return hmac.Equal(mac.Sum(nil), sigBytes)
}

// HandleWhatsAppWebhook parses inbound Meta WhatsApp Cloud API messages, stores them, and triggers auto-acknowledgement.
func (s *AppService) HandleWhatsAppWebhook(ctx context.Context, rawBody []byte) error {
	var payload struct {
		Entry []struct {
			Changes []struct {
				Value struct {
					Contacts []struct {
						Profile struct {
							Name string `json:"name"`
						} `json:"profile"`
						WaID string `json:"wa_id"`
					} `json:"contacts"`
					Messages []struct {
						From string `json:"from"`
						ID   string `json:"id"`
						Type string `json:"type"`
						Text struct {
							Body string `json:"body"`
						} `json:"text"`
					} `json:"messages"`
				} `json:"value"`
			} `json:"changes"`
		} `json:"entry"`
	}

	if err := json.Unmarshal(rawBody, &payload); err != nil {
		return domain.NewValidationError("invalid whatsapp webhook payload", nil)
	}

	for _, entry := range payload.Entry {
		for _, change := range entry.Changes {
			val := change.Value
			contactNames := make(map[string]string)
			for _, c := range val.Contacts {
				contactNames[c.WaID] = c.Profile.Name
			}

			for _, msg := range val.Messages {
				if msg.From == "" || msg.ID == "" {
					continue
				}
				bodyText := strings.TrimSpace(msg.Text.Body)
				if bodyText == "" {
					bodyText = fmt.Sprintf("[%s message received on WhatsApp]", firstNonEmpty(msg.Type, "media"))
				}

				conv, err := s.store.GetChatConversationByWhatsAppID(ctx, msg.From)
				if err != nil {
					if !errors.Is(err, domain.ErrNotFound) {
						return err
					}
					tok, _ := generateRandomHex(16)
					conv = &domain.ChatConversation{
						VisitorToken: "wa_" + tok,
						Channel:      domain.ChatChannelWhatsApp,
						WhatsAppWAID: msg.From,
						VisitorName:  firstNonEmpty(contactNames[msg.From], "WhatsApp User"),
						VisitorPhone: "+" + strings.TrimPrefix(msg.From, "+"),
						Topic:        "WhatsApp Inquiry",
						Status:       domain.ChatStatusOpen,
					}
					if err := s.store.CreateChatConversation(ctx, conv); err != nil {
						return err
					}
				}

				chatMsg := &domain.ChatMessage{
					ConversationID:    conv.ID,
					SenderType:        domain.ChatSenderVisitor,
					SenderName:        firstNonEmpty(contactNames[msg.From], conv.VisitorName, "WhatsApp User"),
					Body:              bodyText,
					ExternalMessageID: msg.ID,
				}
				inserted, err := s.store.AppendChatMessage(ctx, chatMsg)
				if err != nil {
					return err
				}
				if inserted {
					defaultChatBroker.publish(ChatEvent{
						Type:           "message",
						ConversationID: conv.ID.String(),
						Conversation:   conv,
						Message:        chatMsg,
						Status:         conv.Status,
					})
				}
			}
		}
	}
	return nil
}

func (s *AppService) sendWhatsAppText(ctx context.Context, toWaID, text string) (string, error) {
	version := firstNonEmpty(s.cfg.WhatsApp.APIVersion, "v21.0")
	endpoint := fmt.Sprintf("https://graph.facebook.com/%s/%s/messages", version, s.cfg.WhatsApp.PhoneNumberID)

	reqBody, _ := json.Marshal(map[string]any{
		"messaging_product": "whatsapp",
		"recipient_type":    "individual",
		"to":                toWaID,
		"type":              "text",
		"text": map[string]any{
			"preview_url": false,
			"body":        text,
		},
	})

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(reqBody))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+s.cfg.WhatsApp.AccessToken)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("whatsapp graph api error (%d): %s", resp.StatusCode, string(respBytes))
	}

	var parsed struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err == nil && len(parsed.Messages) > 0 {
		return parsed.Messages[0].ID, nil
	}
	return "", nil
}

func generateAutomatedConciergeReply(input string) (string, bool) {
	q := strings.ToLower(strings.TrimSpace(input))
	switch {
	case strings.Contains(q, "e-commerce") || strings.Contains(q, "ecommerce") || strings.Contains(q, "store") || strings.Contains(q, "shop") || strings.Contains(q, "marketplace") || strings.Contains(q, "checkout"):
		return "We build custom e-commerce platforms with product catalogs, inventory & order management, and secure payment integrations (Paystack, Flutterwave, Stripe). Would you like to share what you're selling and whether you also need a mobile app or delivery tracking?", true
	case strings.Contains(q, "mobile") || strings.Contains(q, "ios") || strings.Contains(q, "android") || strings.Contains(q, "app"):
		return "We develop standalone iOS & Android mobile apps—or connect them seamlessly to your existing website or backend—with full App Store and Google Play deployment. What core features does your mobile app need?", true
	case strings.Contains(q, "e-learning") || strings.Contains(q, "elearning") || strings.Contains(q, "lms") || strings.Contains(q, "course") || strings.Contains(q, "portal") || strings.Contains(q, "dashboard"):
		return "We build custom client and e-learning portals with structured learner onboarding, course delivery, and member management. Are you looking to launch a new portal or upgrade an existing system?", true
	case strings.Contains(q, "web") || strings.Contains(q, "site") || strings.Contains(q, "redesign"):
		return "We design and engineer fast, mobile-ready company websites and web applications tailored for credibility and conversion, with 100% client ownership. Are you building from scratch or redesigning an existing site?", true
	case strings.Contains(q, "automat") || strings.Contains(q, "workflow") || strings.Contains(q, "crm") || strings.Contains(q, "email") || strings.Contains(q, "marketing"):
		return "We connect your internal tools, automate client follow-ups and reporting, and integrate structured email marketing workflows. Which manual processes are slowing your team down most right now?", true
	case strings.Contains(q, "price") || strings.Contains(q, "cost") || strings.Contains(q, "quote") || strings.Contains(q, "budget") || strings.Contains(q, "timeline") || strings.Contains(q, "how long"):
		return "Every engagement begins with a focused discovery call to align on scope, after which we provide a clear milestone plan and tailored proposal. Connect with our team below whenever you're ready to schedule.", true
	case strings.Contains(q, "human") || strings.Contains(q, "agent") || strings.Contains(q, "support") || strings.Contains(q, "talk") || strings.Contains(q, "live") || strings.Contains(q, "speak"):
		return "We'd be glad to connect you directly with our team. Use the option below to start a live conversation or continue on WhatsApp.", true
	default:
		return "Thanks for reaching out to 0906 Technologies. Tell us a bit about what your organization wants to build or improve, and our team can guide you on the right approach.", false
	}
}

func generateRandomHex(numBytes int) (string, error) {
	b := make([]byte, numBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
