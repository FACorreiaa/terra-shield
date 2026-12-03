package httpx

import (
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// SSE frames server-sent events and flushes each one, with a write
// deadline that drops a client whose connection stopped taking data. It is
// safe for concurrent use (a turn's events and its heartbeat).
type SSE struct {
	mu      sync.Mutex
	w       io.Writer
	rc      *http.ResponseController
	timeout time.Duration
}

// StartSSE sends the event-stream headers and a 200, and returns the
// writer.
func StartSSE(w http.ResponseWriter, writeTimeout time.Duration) *SSE {
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no") // no proxy buffering
	w.WriteHeader(http.StatusOK)
	return &SSE{w: w, rc: http.NewResponseController(w), timeout: writeTimeout}
}

// Send writes raw SSE text and flushes it.
func (s *SSE) Send(raw string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Not every ResponseWriter supports deadlines (tests); a missing one
	// only loses the slow-client guard.
	_ = s.rc.SetWriteDeadline(time.Now().Add(s.timeout))
	if _, err := io.WriteString(s.w, raw); err != nil {
		return err
	}
	return s.rc.Flush()
}

// Message sends a named event with an id. data must be one line (JSON).
func (s *SSE) Message(event string, id int64, data []byte) error {
	return s.Send("id: " + strconv.FormatInt(id, 10) + "\nevent: " + event + "\ndata: " + string(data) + "\n\n")
}

// Event sends a named event without an id. data must be one line (JSON).
func (s *SSE) Event(event string, data []byte) error {
	return s.Send("event: " + event + "\ndata: " + string(data) + "\n\n")
}

// Comment sends an SSE comment, which clients ignore: a heartbeat.
func (s *SSE) Comment(text string) error { return s.Send(": " + text + "\n\n") }
