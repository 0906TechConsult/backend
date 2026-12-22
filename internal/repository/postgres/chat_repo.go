package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// CreateChatConversation inserts a new support conversation.
func (s *Store) CreateChatConversation(ctx context.Context, c *domain.ChatConversation) error {
	const q = `
		INSERT INTO chat_conversations (
			visitor_token, channel, whatsapp_wa_id, visitor_name, visitor_email,
			visitor_phone, company_name, topic, status
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, last_message_at, created_at, updated_at`

	err := s.pool.QueryRow(
		ctx,
		q,
		c.VisitorToken,
		string(c.Channel),
		c.WhatsAppWAID,
		c.VisitorName,
		c.VisitorEmail,
		c.VisitorPhone,
		c.CompanyName,
		c.Topic,
		string(c.Status),
	).Scan(&c.ID, &c.LastMessageAt, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return fmt.Errorf("create chat conversation: %w", err)
	}
	return nil
}

// GetChatConversationByToken fetches a conversation by its visitor_token.
func (s *Store) GetChatConversationByToken(ctx context.Context, token string) (*domain.ChatConversation, error) {
	const q = `
		SELECT id, visitor_token, channel, whatsapp_wa_id, visitor_name, visitor_email,
		       visitor_phone, company_name, topic, status, assigned_admin_id,
		       last_message_at, created_at, updated_at
		FROM chat_conversations
		WHERE visitor_token = $1`

	return s.scanChatConversation(s.pool.QueryRow(ctx, q, token))
}

// GetChatConversationByID fetches a conversation by UUID.
func (s *Store) GetChatConversationByID(ctx context.Context, id uuid.UUID) (*domain.ChatConversation, error) {
	const q = `
		SELECT id, visitor_token, channel, whatsapp_wa_id, visitor_name, visitor_email,
		       visitor_phone, company_name, topic, status, assigned_admin_id,
		       last_message_at, created_at, updated_at
		FROM chat_conversations
		WHERE id = $1`

	return s.scanChatConversation(s.pool.QueryRow(ctx, q, id))
}

// GetChatConversationByWhatsAppID fetches the most recent active conversation for a WhatsApp WA ID.
func (s *Store) GetChatConversationByWhatsAppID(ctx context.Context, waID string) (*domain.ChatConversation, error) {
	const q = `
		SELECT id, visitor_token, channel, whatsapp_wa_id, visitor_name, visitor_email,
		       visitor_phone, company_name, topic, status, assigned_admin_id,
		       last_message_at, created_at, updated_at
		FROM chat_conversations
		WHERE whatsapp_wa_id = $1 AND status <> 'resolved'
		ORDER BY last_message_at DESC
		LIMIT 1`

	return s.scanChatConversation(s.pool.QueryRow(ctx, q, waID))
}

func (s *Store) scanChatConversation(row pgx.Row) (*domain.ChatConversation, error) {
	var c domain.ChatConversation
	var ch, st string
	err := row.Scan(
		&c.ID,
		&c.VisitorToken,
		&ch,
		&c.WhatsAppWAID,
		&c.VisitorName,
		&c.VisitorEmail,
		&c.VisitorPhone,
		&c.CompanyName,
		&c.Topic,
		&st,
		&c.AssignedAdminID,
		&c.LastMessageAt,
		&c.CreatedAt,
		&c.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("conversation not found")
		}
		return nil, fmt.Errorf("scan chat conversation: %w", err)
	}
	c.Channel = domain.ChatChannel(ch)
	c.Status = domain.ChatStatus(st)
	return &c, nil
}

// AppendChatMessage inserts a message and bumps conversation timestamps atomically.
// If external_message_id already exists, returns (false, nil) for idempotency.
func (s *Store) AppendChatMessage(ctx context.Context, m *domain.ChatMessage) (bool, error) {
	meta := m.Metadata
	if len(meta) == 0 {
		meta = json.RawMessage(`{}`)
	}

	var extID *string
	if strings.TrimSpace(m.ExternalMessageID) != "" {
		v := strings.TrimSpace(m.ExternalMessageID)
		extID = &v
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin chat message tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const insertQ = `
		INSERT INTO chat_messages (
			conversation_id, sender_type, sender_name, body, external_message_id, metadata
		) VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (external_message_id) DO NOTHING
		RETURNING id, created_at`

	err = tx.QueryRow(
		ctx,
		insertQ,
		m.ConversationID,
		string(m.SenderType),
		m.SenderName,
		m.Body,
		extID,
		meta,
	).Scan(&m.ID, &m.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, fmt.Errorf("insert chat message: %w", err)
	}

	const bumpQ = `
		UPDATE chat_conversations
		SET last_message_at = $2, updated_at = $2
		WHERE id = $1`
	if _, err := tx.Exec(ctx, bumpQ, m.ConversationID, m.CreatedAt); err != nil {
		return false, fmt.Errorf("bump conversation timestamp: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit chat message tx: %w", err)
	}
	return true, nil
}

// ListChatMessages returns ordered messages for a conversation.
func (s *Store) ListChatMessages(ctx context.Context, conversationID uuid.UUID) ([]domain.ChatMessage, error) {
	const q = `
		SELECT id, conversation_id, sender_type, sender_name, body,
		       COALESCE(external_message_id, ''), metadata, created_at
		FROM chat_messages
		WHERE conversation_id = $1
		ORDER BY created_at ASC
		LIMIT 250`

	rows, err := s.pool.Query(ctx, q, conversationID)
	if err != nil {
		return nil, fmt.Errorf("list chat messages: %w", err)
	}
	defer rows.Close()

	out := make([]domain.ChatMessage, 0)
	for rows.Next() {
		var m domain.ChatMessage
		var sender string
		if err := rows.Scan(
			&m.ID,
			&m.ConversationID,
			&sender,
			&m.SenderName,
			&m.Body,
			&m.ExternalMessageID,
			&m.Metadata,
			&m.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan chat message: %w", err)
		}
		m.SenderType = domain.ChatSenderType(sender)
		out = append(out, m)
	}
	return out, rows.Err()
}

// UpdateChatConversationContactAndStatus updates contact details and escalates/changes status.
func (s *Store) UpdateChatConversationContactAndStatus(
	ctx context.Context,
	id uuid.UUID,
	name, email, phone, company, topic string,
	status domain.ChatStatus,
	assignedAdminID *uuid.UUID,
) error {
	const q = `
		UPDATE chat_conversations
		SET visitor_name = COALESCE(NULLIF($2, ''), visitor_name),
		    visitor_email = COALESCE(NULLIF($3, ''), visitor_email),
		    visitor_phone = COALESCE(NULLIF($4, ''), visitor_phone),
		    company_name = COALESCE(NULLIF($5, ''), company_name),
		    topic = COALESCE(NULLIF($6, ''), topic),
		    status = $7,
		    assigned_admin_id = COALESCE($8, assigned_admin_id),
		    updated_at = NOW()
		WHERE id = $1`

	ct, err := s.pool.Exec(ctx, q, id, name, email, phone, company, topic, string(status), assignedAdminID)
	if err != nil {
		return fmt.Errorf("update chat conversation: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return domain.NewNotFoundError("conversation not found")
	}
	return nil
}

// ListChatConversations returns admin inbox conversations filtered optionally by status or channel.
func (s *Store) ListChatConversations(
	ctx context.Context,
	statusFilter, channelFilter string,
	limit int,
) ([]domain.ChatConversation, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}

	const q = `
		SELECT c.id, c.channel, c.whatsapp_wa_id, c.visitor_name, c.visitor_email,
		       c.visitor_phone, c.company_name, c.topic, c.status, c.assigned_admin_id,
		       c.last_message_at, c.created_at, c.updated_at,
		       COALESCE((
		           SELECT m.body FROM chat_messages m
		           WHERE m.conversation_id = c.id
		           ORDER BY m.created_at DESC
		           LIMIT 1
		       ), '') AS last_message,
		       (
		           SELECT COUNT(*)::int FROM chat_messages m
		           WHERE m.conversation_id = c.id
		       ) AS message_count
		FROM chat_conversations c
		WHERE ($1 = '' OR $1 = 'all' OR c.status = $1)
		  AND ($2 = '' OR $2 = 'all' OR c.channel = $2)
		ORDER BY c.last_message_at DESC
		LIMIT $3`

	rows, err := s.pool.Query(ctx, q, strings.TrimSpace(statusFilter), strings.TrimSpace(channelFilter), limit)
	if err != nil {
		return nil, fmt.Errorf("list chat conversations: %w", err)
	}
	defer rows.Close()

	out := make([]domain.ChatConversation, 0)
	for rows.Next() {
		var c domain.ChatConversation
		var ch, st string
		if err := rows.Scan(
			&c.ID,
			&ch,
			&c.WhatsAppWAID,
			&c.VisitorName,
			&c.VisitorEmail,
			&c.VisitorPhone,
			&c.CompanyName,
			&c.Topic,
			&st,
			&c.AssignedAdminID,
			&c.LastMessageAt,
			&c.CreatedAt,
			&c.UpdatedAt,
			&c.LastMessage,
			&c.MessageCount,
		); err != nil {
			return nil, fmt.Errorf("scan chat conversation row: %w", err)
		}
		c.Channel = domain.ChatChannel(ch)
		c.Status = domain.ChatStatus(st)
		out = append(out, c)
	}
	return out, rows.Err()
}
