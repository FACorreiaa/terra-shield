package domain

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
)

// AgentRetention is how long an idle Ask conversation is kept (ADR 40).
const AgentRetention = 24 * time.Hour

// ErrConversationBusy is a conversation another turn is running on.
var ErrConversationBusy = errors.New("conversation busy")

// AgentConversation is one stored Ask conversation. It holds no IP and no
// identity.
type AgentConversation struct {
	ID       uuid.UUID
	Provider string
	Model    string
	Native   json.RawMessage // the provider's own transcript; nil before the first turn
	Summary  string          // plain history: user messages and answers, newest kept
	// Events are the events its tools returned, the newest last: the ones
	// an answer may cite.
	Events []AgentEvent
	Turns  int
	// ContextTokens is the input size of the last step sent: how large the
	// conversation has grown.
	ContextTokens int64
}

// AgentEvent is an event Ask's tools returned in a conversation: one its
// answers may cite. The other fields are what an answer names it by.
type AgentEvent struct {
	ID        string     `json:"id"`
	Type      EventType  `json:"type"`
	Title     string     `json:"title"`
	Summary   string     `json:"summary,omitempty"` // conflicts only: where it was
	StartedAt *time.Time `json:"startedAt,omitempty"`
	UpdatedAt time.Time  `json:"updatedAt"`
}

// AgentUsage is what one provider attempt cost.
type AgentUsage struct {
	Day                               time.Time // UTC date
	Provider, Model                   string
	InputTokens, OutputTokens         int64
	CacheReadTokens, CacheWriteTokens int64
	CostMicros                        int64 // micro-USD
}
