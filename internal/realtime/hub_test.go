package realtime

import (
	"encoding/json"
	"testing"
	"time"
)

func TestHubPublishSubscribeAndCleanup(t *testing.T) {
	hub := NewHub()
	sub, unsub := hub.Subscribe("conv-123")
	if hub.RoomCount("conv-123") != 1 {
		t.Fatalf("expected 1 subscriber, got %d", hub.RoomCount("conv-123"))
	}

	hub.Publish("conv-123", Event{
		Type:           EventMessageNew,
		ConversationID: "conv-123",
		Payload:        json.RawMessage(`{"body":"Hello"}`),
	})

	select {
	case ev := <-sub.Ch:
		if ev.Type != EventMessageNew || ev.ConversationID != "conv-123" {
			t.Fatalf("unexpected event: %+v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for hub event")
	}

	unsub()
	if hub.RoomCount("conv-123") != 0 {
		t.Fatalf("expected 0 subscribers after unsub, got %d", hub.RoomCount("conv-123"))
	}
}
