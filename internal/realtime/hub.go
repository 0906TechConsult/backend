// Package realtime provides an in-memory pub/sub hub for live support events.
package realtime

import (
	"encoding/json"
	"sync"
	"time"
)

// EventType enumerates supported real-time Live Support events.
type EventType string

// Supported real-time live support event types.
const (
	EventMessageNew           EventType = "message.new"
	EventMessageRead          EventType = "message.read"
	EventTypingStart          EventType = "typing.start"
	EventTypingStop           EventType = "typing.stop"
	EventAgentAssigned        EventType = "agent.assigned"
	EventAgentPresence        EventType = "agent.presence"
	EventConversationResolved EventType = "conversation.resolved"
)

// Event is the canonical JSON envelope broadcast across rooms and Redis Pub/Sub.
type Event struct {
	Type           EventType       `json:"type"`
	ConversationID string          `json:"conversation_id,omitempty"`
	Payload        json.RawMessage `json:"payload,omitempty"`
	Timestamp      time.Time       `json:"timestamp"`
}

// Subscriber receives non-blocking real-time events for a room.
type Subscriber struct {
	Ch chan Event
}

// Hub manages thread-safe in-memory rooms keyed by conversation ID or "agents".
type Hub struct {
	mu    sync.RWMutex
	rooms map[string]map[*Subscriber]struct{}
}

// NewHub returns an initialized real-time event Hub.
func NewHub() *Hub {
	return &Hub{
		rooms: make(map[string]map[*Subscriber]struct{}),
	}
}

// Subscribe registers a listener on a room and returns the subscriber plus an unsubscribe func.
func (h *Hub) Subscribe(room string) (*Subscriber, func()) {
	sub := &Subscriber{Ch: make(chan Event, 32)}
	h.mu.Lock()
	if h.rooms[room] == nil {
		h.rooms[room] = make(map[*Subscriber]struct{})
	}
	h.rooms[room][sub] = struct{}{}
	h.mu.Unlock()

	return sub, func() {
		h.mu.Lock()
		if subs, ok := h.rooms[room]; ok {
			delete(subs, sub)
			if len(subs) == 0 {
				delete(h.rooms, room)
			}
		}
		h.mu.Unlock()
	}
}

// Publish broadcasts an event to all subscribers in a room without blocking slow consumers.
func (h *Hub) Publish(room string, ev Event) {
	if ev.Timestamp.IsZero() {
		ev.Timestamp = time.Now().UTC()
	}
	h.mu.RLock()
	subs := h.rooms[room]
	for sub := range subs {
		select {
		case sub.Ch <- ev:
		default:
			// Drop oldest-style if buffer full to protect hub latency
		}
	}
	h.mu.RUnlock()
}

// RoomCount returns the number of active subscribers in a room.
func (h *Hub) RoomCount(room string) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.rooms[room])
}
