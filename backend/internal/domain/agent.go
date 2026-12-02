package domain

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
)

// AgentRetention is how long an idle Ask conversation is kept (ADR 39).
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
	Turns    int
	// ContextTokens is the input size of the last step sent: how large the
	// conversation has grown.
	ContextTokens int64
}

// AgentUsage is what one provider attempt cost.
type AgentUsage struct {
	Day                               time.Time // UTC date
	Provider, Model                   string
	InputTokens, OutputTokens         int64
	CacheReadTokens, CacheWriteTokens int64
	CostMicros                        int64 // micro-USD
}
