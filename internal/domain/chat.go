package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// ChatChannel identifies the origin transport of a support conversation.
type ChatChannel string

// Supported chat origin channels.
const (
	ChatChannelWeb      ChatChannel = "web"
	ChatChannelWhatsApp ChatChannel = "whatsapp"
)

// ChatStatus tracks the lifecycle state of a support conversation.
type ChatStatus string

// Chat conversation lifecycle statuses.
const (
	ChatStatusBot      ChatStatus = "bot"
	ChatStatusOpen     ChatStatus = "open"
	ChatStatusAssigned ChatStatus = "assigned"
	ChatStatusResolved ChatStatus = "resolved"
)

// ChatSenderType identifies who authored a message in a conversation.
type ChatSenderType string

// Chat message sender roles.
const (
	ChatSenderVisitor ChatSenderType = "visitor"
	ChatSenderBot     ChatSenderType = "bot"
	ChatSenderAgent   ChatSenderType = "agent"
	ChatSenderSystem  ChatSenderType = "system"
)

// ChatConversation represents a persistent customer support thread across Web or WhatsApp.
type ChatConversation struct {
	ID              uuid.UUID   `json:"id"`
	VisitorToken    string      `json:"visitor_token,omitempty"`
	Channel         ChatChannel `json:"channel"`
	WhatsAppWAID    string      `json:"whatsapp_wa_id,omitempty"`
	VisitorName     string      `json:"visitor_name"`
	VisitorEmail    string      `json:"visitor_email"`
	VisitorPhone    string      `json:"visitor_phone"`
	CompanyName     string      `json:"company_name"`
	Topic           string      `json:"topic"`
	Status          ChatStatus  `json:"status"`
	AssignedAdminID *uuid.UUID  `json:"assigned_admin_id,omitempty"`
	LastMessageAt   time.Time   `json:"last_message_at"`
	CreatedAt       time.Time   `json:"created_at"`
	UpdatedAt       time.Time   `json:"updated_at"`
	LastMessage     string      `json:"last_message,omitempty"`
	MessageCount    int         `json:"message_count,omitempty"`
}

// ChatMessage represents a single message inside a support conversation.
type ChatMessage struct {
	ID                uuid.UUID       `json:"id"`
	ConversationID    uuid.UUID       `json:"conversation_id"`
	SenderType        ChatSenderType  `json:"sender_type"`
	SenderName        string          `json:"sender_name"`
	Body              string          `json:"body"`
	ExternalMessageID string          `json:"external_message_id,omitempty"`
	Metadata          json.RawMessage `json:"metadata,omitempty"`
	CreatedAt         time.Time       `json:"created_at"`
}

// ChatThreadDetail bundles a conversation with its ordered message history.
type ChatThreadDetail struct {
	Conversation *ChatConversation `json:"conversation"`
	Messages     []ChatMessage     `json:"messages"`
}
