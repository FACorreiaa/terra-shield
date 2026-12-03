package agent

// Event is one stream event (docs/agent.md "Stream events"): its SSE name
// and its JSON data.
type Event struct {
	Name string
	Data any
}

// Emit sends one event to the client. An error means the client is gone,
// and the turn ends.
type Emit func(Event) error

// Error codes of the error event.
const (
	CodeUnavailable = "unavailable" // every enabled provider failed
	CodeSteps       = "steps"       // the model kept calling tools past the step limit
	CodeTimeout     = "timeout"     // the turn ran past its deadline
	CodeInternal    = "internal"
)

func conversationEvent(id, provider, model string) Event {
	return Event{"conversation", map[string]string{"id": id, "provider": provider, "model": model}}
}

func textEvent(delta string) Event { return Event{"text", map[string]string{"delta": delta}} }

func toolEvent(name, status string) Event {
	return Event{"tool", map[string]string{"name": name, "status": status}}
}

func actionEvent(typ string, fields map[string]any) Event {
	data := make(map[string]any, len(fields)+1)
	for k, v := range fields {
		data[k] = v
	}
	data["type"] = typ
	return Event{"action", data}
}

func noticeEvent(provider string) Event {
	return Event{"notice", map[string]string{"kind": "failover", "provider": provider}}
}

func resetEvent() Event { return Event{"reset", struct{}{}} }

func doneEvent(citations []string, provider string) Event {
	return Event{"done", map[string]any{"citations": citations, "provider": provider}}
}

func errorEvent(code, message string) Event {
	return Event{"error", map[string]string{"code": code, "message": message}}
}

var errorMessages = map[string]string{
	CodeUnavailable: "Ask is unavailable right now. Try again in a few minutes.",
	CodeSteps:       "That question needed more lookups than one answer allows. Try asking something narrower.",
	CodeTimeout:     "That took too long to answer. Try again, or ask something narrower.",
	CodeInternal:    "Something went wrong. Try again.",
}
