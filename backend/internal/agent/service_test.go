package agent

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"shield/internal/agent/llm"
	"shield/internal/agent/llm/llmtest"
	"shield/internal/agent/tools"
	"shield/internal/domain"
)

// memStore is an in-memory Store.
type memStore struct {
	mu     sync.Mutex
	convs  map[uuid.UUID]Conversation
	leased map[uuid.UUID]bool
	usage  []domain.AgentUsage
	saves  int
}

func newMemStore() *memStore {
	return &memStore{convs: map[uuid.UUID]Conversation{}, leased: map[uuid.UUID]bool{}}
}

func (m *memStore) Acquire(_ context.Context, id uuid.UUID, _ time.Duration) (Conversation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.convs[id]
	if !ok {
		return Conversation{}, domain.ErrNotFound
	}
	if m.leased[id] {
		return Conversation{}, ErrBusy
	}
	m.leased[id] = true
	return c, nil
}

func (m *memStore) Release(_ context.Context, id uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.leased, id)
	return nil
}

func (m *memStore) Save(ctx context.Context, c *Conversation, replaces *uuid.UUID) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	must := c.ID // the row a later turn updates, or a hand-off replaces
	if replaces != nil {
		must = *replaces
	}
	if _, ok := m.convs[must]; !ok && (c.Turns > 1 || replaces != nil) {
		return nil // cleared during the turn
	}
	if replaces != nil {
		delete(m.convs, *replaces)
		delete(m.leased, *replaces)
	}
	m.convs[c.ID] = *c
	delete(m.leased, c.ID)
	m.saves++
	return nil
}

func (m *memStore) Delete(_ context.Context, id uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.convs, id)
	return nil
}

func (m *memStore) AddUsage(_ context.Context, u domain.AgentUsage) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.usage = append(m.usage, u)
	return nil
}

func (m *memStore) SpentMicros(_ context.Context, day time.Time) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var n int64
	for _, u := range m.usage {
		if u.Day.Equal(day) {
			n += u.CostMicros
		}
	}
	return n, nil
}

// eventsStub returns one event for every search.
type eventsStub struct{}

const eventID = "0b4a5c56-6d1f-4b39-9a39-3c6a1f0e8a11"

func (eventsStub) List(context.Context, domain.EventQuery) ([]domain.EventRecord, bool, error) {
	return []domain.EventRecord{{ID: eventID, SourceID: "usgs", Event: domain.Event{Title: "M 6.1 near Tokyo"}}}, false, nil
}

func (eventsStub) ConflictDeaths(context.Context, domain.EventQuery) (domain.ConflictDeaths, bool, error) {
	return domain.ConflictDeaths{}, false, nil
}

func (eventsStub) FirstSeen(context.Context) (time.Time, error) { return time.Time{}, nil }

func (eventsStub) Detail(context.Context, uuid.UUID) (domain.EventDetail, error) {
	return domain.EventDetail{}, domain.ErrNotFound
}

var testNow = time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

func newService(t *testing.T, store Store, cfg Config, providers ...llm.Provider) *Service {
	t.Helper()
	reg, err := tools.NewRegistry(append(tools.DataTools(tools.Deps{Events: eventsStub{}, Now: func() time.Time { return testNow }}), tools.ActionTools()...)...)
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(providers, reg, store, cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return testNow }
	return s
}

// recorder collects events; it fails once failAfter events were sent.
type recorder struct {
	events    []Event
	failAfter int
}

func (r *recorder) emit(e Event) error {
	if r.failAfter > 0 && len(r.events) >= r.failAfter {
		return errors.New("client gone")
	}
	r.events = append(r.events, e)
	return nil
}

func (r *recorder) names() string {
	var out []string
	for _, e := range r.events {
		out = append(out, e.Name)
	}
	return strings.Join(out, " ")
}

func (r *recorder) find(name string) map[string]any {
	for _, e := range r.events {
		if e.Name == name {
			b, _ := json.Marshal(e.Data)
			var m map[string]any
			_ = json.Unmarshal(b, &m)
			return m
		}
	}
	return nil
}

func (r *recorder) text() string {
	var b strings.Builder
	for _, e := range r.events {
		if e.Name == "text" {
			b.WriteString(e.Data.(map[string]string)["delta"])
		}
	}
	return b.String()
}

func turn(t *testing.T, s *Service, req Request) *recorder {
	t.Helper()
	run, err := s.Start(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	rec := &recorder{}
	run.Stream(context.Background(), rec.emit)
	return rec
}

func call(name, input string) llm.ToolCall {
	return llm.ToolCall{ID: "call-" + name, Name: name, Input: json.RawMessage(input)}
}

var allCaps = []string{"map.fit", "map.flyTo", "filters.set", "layer.set:flights", "event.open", "country.open", "events.highlight"}

func TestTurnWithToolsAndCitations(t *testing.T) {
	p := llmtest.New("anthropic",
		llmtest.Reply{Text: "Checking. ", Calls: []llm.ToolCall{call("search_events", `{"types":["earthquake"]}`)}, Usage: llm.Usage{InputTokens: 1000, OutputTokens: 50}},
		llmtest.Reply{Calls: []llm.ToolCall{call("events_highlight", `{"ids":["`+eventID+`"]}`), call("map_fit", `{"bbox":[138,34,141,37]}`)}, Usage: llm.Usage{InputTokens: 1200, OutputTokens: 40}},
		llmtest.Reply{Text: "USGS reports an M 6.1 earthquake near Tokyo.", Usage: llm.Usage{InputTokens: 1400, OutputTokens: 30}},
	)
	store := newMemStore()
	s := newService(t, store, Config{Prices: map[string]Price{"anthropic": {Input: 1, Output: 5}}}, p)
	rec := turn(t, s, Request{Message: "Any quakes in Japan?", Context: json.RawMessage(`{"zoom":5}`), Capabilities: allCaps})

	want := "conversation text text tool tool tool action tool tool action tool text text done"
	if got := rec.names(); got != want {
		t.Fatalf("events:\n got %s\nwant %s", got, want)
	}
	done := rec.find("done")
	if cites, _ := done["citations"].([]any); len(cites) != 1 || cites[0] != eventID || done["provider"] != "anthropic" {
		t.Errorf("done = %v", done)
	}
	if a := rec.find("action"); a["type"] != "events.highlight" {
		t.Errorf("first action = %v", a)
	}

	id, _ := uuid.Parse(rec.find("conversation")["id"].(string))
	c := store.convs[id]
	if c.Turns != 1 || c.Provider != "anthropic" || c.ContextTokens != 1400 || !strings.Contains(c.Summary, "Ask: Checking. USGS reports") {
		t.Errorf("saved = %+v", c)
	}
	if len(store.usage) != 1 || store.usage[0].CostMicros != 3600+600 {
		t.Errorf("usage = %+v", store.usage)
	}
	if store.leased[id] {
		t.Error("lease kept")
	}
	if p.Systems[0] != SystemPrompt {
		t.Error("system prompt not sent")
	}
}

func TestSecondTurnResumes(t *testing.T) {
	p := llmtest.New("anthropic", llmtest.Reply{Text: "One."}, llmtest.Reply{Text: "Two."})
	store := newMemStore()
	s := newService(t, store, Config{}, p)
	first := turn(t, s, Request{Message: "first"})
	id, _ := uuid.Parse(first.find("conversation")["id"].(string))

	second := turn(t, s, Request{ConversationID: &id, Message: "second", Provider: "anthropic"})
	if got := second.find("conversation")["id"]; got != id.String() {
		t.Errorf("new conversation %v", got)
	}
	var msgs []llmtest.Message
	_ = json.Unmarshal(store.convs[id].Native, &msgs)
	if len(msgs) != 4 || !strings.HasSuffix(msgs[2].Text, "second") || store.convs[id].Turns != 2 {
		t.Errorf("transcript = %+v", msgs)
	}
}

func TestBusyConversation(t *testing.T) {
	p := llmtest.New("anthropic", llmtest.Reply{Text: "One."})
	store := newMemStore()
	s := newService(t, store, Config{}, p)
	id, _ := uuid.Parse(turn(t, s, Request{Message: "first"}).find("conversation")["id"].(string))
	if _, err := s.Start(context.Background(), Request{ConversationID: &id, Message: "a"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Start(context.Background(), Request{ConversationID: &id, Message: "b"}); !errors.Is(err, ErrBusy) {
		t.Errorf("second start = %v, want ErrBusy", err)
	}
}

func TestStepLimit(t *testing.T) {
	p := llmtest.New("anthropic")
	for i := 0; i < 3; i++ {
		p.Push(llmtest.Reply{Calls: []llm.ToolCall{call("search_events", `{}`)}, Usage: llm.Usage{InputTokens: 10}})
	}
	store := newMemStore()
	s := newService(t, store, Config{MaxSteps: 3}, p)
	rec := turn(t, s, Request{Message: "loop"})
	if e := rec.find("error"); e["code"] != CodeSteps {
		t.Errorf("error = %v", e)
	}
	if store.saves != 0 {
		t.Error("an unfinished turn was saved")
	}
	if len(store.usage) != 1 || store.usage[0].InputTokens != 30 {
		t.Errorf("usage = %+v", store.usage)
	}
}

func TestLastStepNote(t *testing.T) {
	p := llmtest.New("anthropic",
		llmtest.Reply{Calls: []llm.ToolCall{call("search_events", `{}`)}},
		llmtest.Reply{Calls: []llm.ToolCall{call("search_events", `{}`)}},
		llmtest.Reply{Text: "Done."},
	)
	store := newMemStore()
	s := newService(t, store, Config{MaxSteps: 3}, p)
	rec := turn(t, s, Request{Message: "q"})
	if rec.find("done") == nil {
		t.Fatalf("events %s", rec.names())
	}
	id, _ := uuid.Parse(rec.find("conversation")["id"].(string))
	var msgs []llmtest.Message
	_ = json.Unmarshal(store.convs[id].Native, &msgs)
	notes := 0
	for _, m := range msgs {
		if m.Role == "note" {
			notes++
			if m.Text != lastStepNote {
				t.Errorf("note = %q", m.Text)
			}
		}
	}
	if notes != 1 || msgs[len(msgs)-2].Role != "note" {
		t.Errorf("note not before the last step: %+v", msgs)
	}
}

func TestFailoverMidAnswer(t *testing.T) {
	a := llmtest.New("anthropic",
		llmtest.Reply{Calls: []llm.ToolCall{call("map_fit", `{"bbox":[0,0,1,1]}`)}},
		llmtest.Reply{Text: "Half an ans", Err: llm.ErrUnavailable, Usage: llm.Usage{InputTokens: 5}},
	)
	g := llmtest.New("gemini",
		llmtest.Reply{Calls: []llm.ToolCall{call("map_fit", `{"bbox":[0,0,1,1]}`)}},
		llmtest.Reply{Text: "Full answer."},
	)
	store := newMemStore()
	s := newService(t, store, Config{Order: []string{"anthropic", "gemini"}}, a, g)
	rec := turn(t, s, Request{Message: "q", Capabilities: allCaps})

	want := "conversation tool action tool text text reset notice conversation tool tool text text done"
	if got := rec.names(); got != want {
		t.Fatalf("events:\n got %s\nwant %s", got, want)
	}
	if n := rec.find("notice"); n["provider"] != "gemini" {
		t.Errorf("notice = %v", n)
	}
	if d := rec.find("done"); d["provider"] != "gemini" {
		t.Errorf("done = %v", d)
	}
	if len(store.convs) != 1 || len(store.usage) != 1 || store.usage[0].Provider != "anthropic" {
		t.Errorf("convs %d, usage %+v", len(store.convs), store.usage)
	}
	for _, c := range store.convs {
		if c.Provider != "gemini" {
			t.Errorf("saved with %s", c.Provider)
		}
	}
}

func TestFailoverCarriesHistory(t *testing.T) {
	a := llmtest.New("anthropic", llmtest.Reply{Text: "First answer."}, llmtest.Reply{Err: llm.ErrOutOfCredits})
	g := llmtest.New("gemini", llmtest.Reply{Text: "Second answer."})
	store := newMemStore()
	s := newService(t, store, Config{}, a, g)
	id, _ := uuid.Parse(turn(t, s, Request{Message: "first question"}).find("conversation")["id"].(string))
	rec := turn(t, s, Request{ConversationID: &id, Message: "second question"})
	var newID uuid.UUID
	for _, e := range rec.events {
		if e.Name == "conversation" {
			newID, _ = uuid.Parse(e.Data.(map[string]string)["id"])
		}
	}
	if newID == id {
		t.Fatal("failover kept the conversation")
	}
	var msgs []llmtest.Message
	_ = json.Unmarshal(store.convs[newID].Native, &msgs)
	if !strings.Contains(msgs[0].Text, "<earlier_conversation>\nUser: first question\nAsk: First answer.") {
		t.Errorf("hand-off text = %q", msgs[0].Text)
	}
	if store.leased[id] {
		t.Error("old conversation still leased")
	}
}

// A follow-up cites events from earlier turns, also after each of the ways
// a conversation continues in a new one.
func TestFollowUpCitesEarlierEvents(t *testing.T) {
	search := []llmtest.Reply{
		{Calls: []llm.ToolCall{call("search_events", `{}`)}},
		{Text: "USGS reports one earthquake."},
	}
	open := []llmtest.Reply{
		{Calls: []llm.ToolCall{call("event_open", `{"id":"`+eventID+`"}`)}},
		{Text: "Opened it."},
	}
	named := []llmtest.Reply{{Text: "It was the M 6.1 near Tokyo."}}
	for _, c := range []struct {
		name         string
		a, g         []llmtest.Reply
		cfg          Config
		anthropicOff bool // for the second turn
	}{
		{name: "same conversation", a: slices.Concat(search, open)},
		{name: "named, not opened", a: slices.Concat(search, named)},
		{name: "failover", a: append(slices.Clone(search), llmtest.Reply{Err: llm.ErrUnavailable}), g: open},
		{name: "growth cap", a: slices.Concat(search, open), cfg: Config{MaxTurns: 1}},
		{name: "provider turned off", a: search, g: open, anthropicOff: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			store := newMemStore()
			a, g := llmtest.New("anthropic", c.a...), llmtest.New("gemini", c.g...)
			s := newService(t, store, c.cfg, a, g)
			id, _ := uuid.Parse(turn(t, s, Request{Message: "Any quakes?"}).find("conversation")["id"].(string))
			if c.anthropicOff {
				s = newService(t, store, c.cfg, g)
			}
			done := turn(t, s, Request{ConversationID: &id, Message: "Show me the biggest", Capabilities: allCaps}).find("done")
			if cites, _ := done["citations"].([]any); len(cites) != 1 || cites[0] != eventID {
				t.Errorf("done = %v", done)
			}
		})
	}
}

func TestAllProvidersFail(t *testing.T) {
	a := llmtest.New("anthropic", llmtest.Reply{Err: llm.ErrRefused})
	g := llmtest.New("gemini", llmtest.Reply{Err: llm.ErrUnavailable})
	store := newMemStore()
	s := newService(t, store, Config{}, a, g)
	rec := turn(t, s, Request{Message: "q"})
	if e := rec.find("error"); e["code"] != CodeUnavailable {
		t.Errorf("events %s, error %v", rec.names(), e)
	}
	if store.saves != 0 {
		t.Error("saved")
	}
}

func TestOtherErrorsDoNotFailOver(t *testing.T) {
	a := llmtest.New("anthropic", llmtest.Reply{Err: errors.New("400 bad request")})
	g := llmtest.New("gemini", llmtest.Reply{Text: "x"})
	s := newService(t, newMemStore(), Config{}, a, g)
	if e := turn(t, s, Request{Message: "q"}).find("error"); e["code"] != CodeInternal {
		t.Errorf("error = %v", e)
	}
	if g.Left() != 1 {
		t.Error("failed over on a request error")
	}
}

func TestClientGoneRollsBack(t *testing.T) {
	p := llmtest.New("anthropic", llmtest.Reply{Calls: []llm.ToolCall{call("search_events", `{}`)}}, llmtest.Reply{Text: "Answer."})
	store := newMemStore()
	s := newService(t, store, Config{}, p)
	run, err := s.Start(context.Background(), Request{Message: "q"})
	if err != nil {
		t.Fatal(err)
	}
	rec := &recorder{failAfter: 3}
	run.Stream(context.Background(), rec.emit)
	if store.saves != 0 || rec.find("error") != nil {
		t.Errorf("saves %d, events %s", store.saves, rec.names())
	}
}

// A client that leaves during a later turn leaves the conversation as it
// was, free for the next message, whenever it leaves.
func TestClientLeavingKeepsTheLastTurn(t *testing.T) {
	for _, leaveAt := range []string{"tool", "text"} {
		p := llmtest.New("anthropic", llmtest.Reply{Text: "One."},
			llmtest.Reply{Calls: []llm.ToolCall{call("search_events", `{}`)}}, llmtest.Reply{Text: "Two."})
		store := newMemStore()
		s := newService(t, store, Config{}, p)
		id, _ := uuid.Parse(turn(t, s, Request{Message: "first"}).find("conversation")["id"].(string))
		before := store.convs[id]
		run, err := s.Start(context.Background(), Request{ConversationID: &id, Message: "second"})
		if err != nil {
			t.Fatal(err)
		}
		ctx, leave := context.WithCancel(context.Background())
		rec := &recorder{}
		run.Stream(ctx, func(e Event) error {
			if e.Name == leaveAt {
				leave()
			}
			return rec.emit(e)
		})
		if got := store.convs[id]; got.Turns != 1 || string(got.Native) != string(before.Native) || store.leased[id] {
			t.Errorf("left at %s: %d turns, leased %v", leaveAt, got.Turns, store.leased[id])
		}
		if rec.find("done") != nil || rec.find("error") != nil {
			t.Errorf("left at %s: events %s", leaveAt, rec.names())
		}
	}
}

// The whole answer reached the user: the deadline does not lose it.
func TestAnswerAtTheDeadlineIsKept(t *testing.T) {
	p := llmtest.New("anthropic", llmtest.Reply{Text: "Just in time."})
	store := newMemStore()
	s := newService(t, store, Config{TurnTimeout: 50 * time.Millisecond}, p)
	run, err := s.Start(context.Background(), Request{Message: "q"})
	if err != nil {
		t.Fatal(err)
	}
	rec := &recorder{}
	run.Stream(context.Background(), func(e Event) error {
		if e.Name == "text" {
			time.Sleep(40 * time.Millisecond) // two deltas: past the deadline
		}
		return rec.emit(e)
	})
	if rec.find("done") == nil || store.saves != 1 {
		t.Errorf("saves %d, events %s", store.saves, rec.names())
	}
}

// Clearing a conversation clears what it continued, too.
func TestHandOffLeavesNothingBehind(t *testing.T) {
	for _, c := range []struct {
		name string
		a, g []llmtest.Reply
		cfg  Config
	}{
		{"growth cap", []llmtest.Reply{{Text: "One."}, {Text: "Two."}}, nil, Config{MaxTurns: 1}},
		{"failover", []llmtest.Reply{{Text: "One."}, {Err: llm.ErrUnavailable}}, []llmtest.Reply{{Text: "Two."}}, Config{}},
	} {
		store := newMemStore()
		s := newService(t, store, c.cfg, llmtest.New("anthropic", c.a...), llmtest.New("gemini", c.g...))
		id, _ := uuid.Parse(turn(t, s, Request{Message: "first"}).find("conversation")["id"].(string))
		if rec := turn(t, s, Request{ConversationID: &id, Message: "second"}); rec.find("done") == nil {
			t.Fatalf("%s: events %s", c.name, rec.names())
		}
		if _, old := store.convs[id]; old || len(store.convs) != 1 {
			t.Errorf("%s: %d conversations kept, the old one: %v", c.name, len(store.convs), old)
		}
	}
}

// A failed hand-off keeps the conversation it would have continued.
func TestFailedHandOffKeepsTheOldOne(t *testing.T) {
	store := newMemStore()
	s := newService(t, store, Config{}, llmtest.New("anthropic", llmtest.Reply{Text: "One."}, llmtest.Reply{Err: llm.ErrUnavailable}), llmtest.New("gemini", llmtest.Reply{Err: llm.ErrUnavailable}))
	id, _ := uuid.Parse(turn(t, s, Request{Message: "first"}).find("conversation")["id"].(string))
	turn(t, s, Request{ConversationID: &id, Message: "second"})
	if c, ok := store.convs[id]; !ok || c.Turns != 1 || store.leased[id] {
		t.Errorf("kept %v, %d turns, leased %v", ok, c.Turns, store.leased[id])
	}
}

func TestAnswersWithoutLastWords(t *testing.T) {
	fit, search := call("map_fit", `{"bbox":[-10,38,-9,39]}`), call("search_events", `{}`)
	highlight := call("events_highlight", `{"ids":["`+eventID+`"]}`)
	for _, c := range []struct {
		name    string
		replies []llmtest.Reply
		caps    []string
		done    bool
	}{
		{"only an action", []llmtest.Reply{{Calls: []llm.ToolCall{fit}}, {}}, allCaps, true},
		{"an action this app lacks, then silence twice", []llmtest.Reply{{Calls: []llm.ToolCall{fit}}, {}, {}}, nil, false},
		{"an action this app lacks, explained when asked again", []llmtest.Reply{{Calls: []llm.ToolCall{fit}}, {}, {Text: "This app cannot move the map."}}, nil, true},
		{"the answer came with its highlight", []llmtest.Reply{{Calls: []llm.ToolCall{search}}, {Text: "One quake.", Calls: []llm.ToolCall{highlight}}, {}}, nil, true},
		{"silence after a lookup, twice", []llmtest.Reply{{Text: "Let me check.", Calls: []llm.ToolCall{search}}, {}, {}}, allCaps, false},
		{"silence after an action and a lookup, twice", []llmtest.Reply{{Calls: []llm.ToolCall{fit, search}}, {}, {}}, allCaps, false},
		{"silence, twice", []llmtest.Reply{{}, {}}, allCaps, false},
		{"an answer when asked again", []llmtest.Reply{{Text: "Let me check.", Calls: []llm.ToolCall{search}}, {}, {Text: "One quake."}}, allCaps, true},
	} {
		store := newMemStore()
		s := newService(t, store, Config{}, llmtest.New("anthropic", c.replies...))
		rec := turn(t, s, Request{Message: "q", Capabilities: c.caps})
		if got := rec.find("done") != nil; got != c.done || (store.saves == 1) != c.done {
			t.Errorf("%s: done %v, saves %d, events %s", c.name, got, store.saves, rec.names())
		}
		if !c.done && rec.find("error")["code"] != CodeUnavailable {
			t.Errorf("%s: error %v", c.name, rec.find("error"))
		}
	}
}

// The API sometimes ends a turn with nothing in it; asked once more, it
// answers. The request stays in the saved transcript, after the silence.
func TestSilenceIsAskedOnce(t *testing.T) {
	p := llmtest.New("anthropic",
		llmtest.Reply{Text: "Let me check.", Calls: []llm.ToolCall{call("search_events", `{}`)}},
		llmtest.Reply{},
		llmtest.Reply{Text: "One quake near Tokyo."},
	)
	store := newMemStore()
	s := newService(t, store, Config{}, p)
	rec := turn(t, s, Request{Message: "q"})
	// The text before the silence is withdrawn, so a restated answer is
	// not shown twice.
	if got := rec.names(); got != "conversation text text tool tool reset text text done" {
		t.Fatalf("events %s", got)
	}
	id, _ := uuid.Parse(rec.find("conversation")["id"].(string))
	var msgs []llmtest.Message
	_ = json.Unmarshal(store.convs[id].Native, &msgs)
	roles := make([]string, len(msgs))
	for i, m := range msgs {
		roles[i] = m.Role
	}
	if got := strings.Join(roles, " "); got != "user assistant tool user assistant" || msgs[3].Text != emptyNote {
		t.Errorf("transcript %s, %+v", got, msgs)
	}
	if store.convs[id].Summary == "" || strings.Contains(store.convs[id].Summary, "Let me check.") {
		t.Errorf("summary %q", store.convs[id].Summary)
	}
}

// Silence before any text needs no reset; every step is paid for.
func TestSilenceFirstIsAskedWithoutReset(t *testing.T) {
	p := llmtest.New("anthropic",
		llmtest.Reply{Usage: llm.Usage{InputTokens: 10}},
		llmtest.Reply{Text: "Nothing near you.", Usage: llm.Usage{InputTokens: 12}},
	)
	store := newMemStore()
	s := newService(t, store, Config{}, p)
	rec := turn(t, s, Request{Message: "q"})
	if got := rec.names(); got != "conversation text text done" {
		t.Fatalf("events %s", got)
	}
	if len(store.usage) != 1 || store.usage[0].InputTokens != 22 {
		t.Errorf("usage = %+v", store.usage)
	}
}

// Asked once a turn, even with a lookup between two silences.
func TestSilenceIsAskedOncePerTurn(t *testing.T) {
	search := call("search_events", `{}`)
	p := llmtest.New("anthropic",
		llmtest.Reply{Calls: []llm.ToolCall{search}},
		llmtest.Reply{},
		llmtest.Reply{Calls: []llm.ToolCall{search}},
		llmtest.Reply{},
		llmtest.Reply{Text: "never asked"},
	)
	store := newMemStore()
	s := newService(t, store, Config{}, p)
	rec := turn(t, s, Request{Message: "q"})
	if rec.find("error")["code"] != CodeUnavailable || p.Left() != 1 || store.saves != 0 {
		t.Errorf("events %s, left %d, saves %d", rec.names(), p.Left(), store.saves)
	}
}

// Asked on the step before the last, the model is told it is the last.
func TestSilenceBeforeTheLastStepCarriesTheLastStepNote(t *testing.T) {
	p := llmtest.New("anthropic",
		llmtest.Reply{Calls: []llm.ToolCall{call("search_events", `{}`)}},
		llmtest.Reply{},
		llmtest.Reply{Text: "Done."},
	)
	store := newMemStore()
	s := newService(t, store, Config{MaxSteps: 3}, p)
	rec := turn(t, s, Request{Message: "q"})
	if rec.find("done") == nil {
		t.Fatalf("events %s", rec.names())
	}
	id, _ := uuid.Parse(rec.find("conversation")["id"].(string))
	var msgs []llmtest.Message
	_ = json.Unmarshal(store.convs[id].Native, &msgs)
	if len(msgs) != 5 || msgs[3].Text != emptyNote+" "+lastStepNote {
		t.Errorf("transcript %+v", msgs)
	}
}

// The last step has no room to ask again.
func TestSilenceOnTheLastStepIsNotAskedAgain(t *testing.T) {
	p := llmtest.New("anthropic",
		llmtest.Reply{Calls: []llm.ToolCall{call("search_events", `{}`)}},
		llmtest.Reply{},
		llmtest.Reply{Text: "never asked"},
	)
	s := newService(t, newMemStore(), Config{MaxSteps: 2}, p)
	rec := turn(t, s, Request{Message: "q"})
	if rec.find("error")["code"] != CodeUnavailable || p.Left() != 1 {
		t.Errorf("events %s, left %d", rec.names(), p.Left())
	}
}

func TestToolCallsPerStepAreCapped(t *testing.T) {
	var calls []llm.ToolCall
	for range 50 {
		calls = append(calls, call("search_events", `{}`))
	}
	store := newMemStore()
	s := newService(t, store, Config{}, llmtest.New("anthropic", llmtest.Reply{Calls: calls}, llmtest.Reply{Text: "Done."}))
	rec := turn(t, s, Request{Message: "q"})
	if n := strings.Count(rec.names(), "tool"); n != 2*maxCallsPerStep {
		t.Errorf("%d tool events, want %d", n, 2*maxCallsPerStep)
	}
	var msgs []llmtest.Message
	for _, c := range store.convs {
		_ = json.Unmarshal(c.Native, &msgs)
	}
	// Every call still has its result: providers refuse a transcript without.
	if res := msgs[2].Results; len(res) != 50 || res[7].IsError || !res[8].IsError || !res[49].IsError {
		t.Errorf("%d results", len(res))
	}
}

func TestRepeatedActionsAreSent(t *testing.T) {
	on, off := call("layer_set", `{"layer":"flights","on":true}`), call("layer_set", `{"layer":"flights","on":false}`)
	s := newService(t, newMemStore(), Config{}, llmtest.New("anthropic", llmtest.Reply{Calls: []llm.ToolCall{on, off, on}}, llmtest.Reply{Text: "Done."}))
	if rec := turn(t, s, Request{Message: "q", Capabilities: allCaps}); strings.Count(rec.names(), "action") != 3 {
		t.Errorf("events %s", rec.names())
	}
}

// The second provider goes elsewhere first, then back to where the failed
// one had gone: the map must end there.
func TestRepeatAfterAnotherActionIsSentAfterAFailover(t *testing.T) {
	x, y := call("map_fit", `{"bbox":[-10,38,-9,39]}`), call("map_fit", `{"bbox":[138,34,141,37]}`)
	s := newService(t, newMemStore(), Config{},
		llmtest.New("anthropic", llmtest.Reply{Calls: []llm.ToolCall{x}}, llmtest.Reply{Err: llm.ErrUnavailable}),
		llmtest.New("gemini", llmtest.Reply{Calls: []llm.ToolCall{y, x}}, llmtest.Reply{Text: "Done."}))
	if rec := turn(t, s, Request{Message: "q", Capabilities: allCaps}); strings.Count(rec.names(), "action") != 3 {
		t.Errorf("events %s", rec.names())
	}
}

func TestCachedTokensAlwaysCost(t *testing.T) {
	p := llmtest.New("anthropic", llmtest.Reply{Text: "One.", Usage: llm.Usage{InputTokens: 1, CacheReadTokens: 10, CacheWriteTokens: 100}})
	store := newMemStore()
	s := newService(t, store, Config{BudgetMicros: 1000, Prices: map[string]Price{"anthropic": {Input: 1, Output: 5}}}, p)
	turn(t, s, Request{Message: "q"})
	if store.usage[0].CostMicros != 111 {
		t.Errorf("cost %d, want 111", store.usage[0].CostMicros)
	}
}

func TestTimeout(t *testing.T) {
	p := llmtest.New("anthropic", llmtest.Reply{Wait: true})
	store := newMemStore()
	s := newService(t, store, Config{TurnTimeout: 50 * time.Millisecond}, p)
	if e := turn(t, s, Request{Message: "q"}).find("error"); e["code"] != CodeTimeout {
		t.Errorf("error = %v", e)
	}
	if store.saves != 0 {
		t.Error("a turn that timed out was saved")
	}
}

func TestGrowthCapStartsANewConversation(t *testing.T) {
	p := llmtest.New("anthropic", llmtest.Reply{Text: "One."}, llmtest.Reply{Text: "Two."})
	store := newMemStore()
	s := newService(t, store, Config{MaxTurns: 1}, p)
	id, _ := uuid.Parse(turn(t, s, Request{Message: "first"}).find("conversation")["id"].(string))
	rec := turn(t, s, Request{ConversationID: &id, Message: "second"})
	newID := rec.find("conversation")["id"]
	if newID == id.String() || rec.find("notice") != nil {
		t.Errorf("conversation %v, events %s", newID, rec.names())
	}
}

func TestExpiredConversationStartsOver(t *testing.T) {
	p := llmtest.New("anthropic", llmtest.Reply{Text: "Hi."})
	s := newService(t, newMemStore(), Config{}, p)
	gone := uuid.New()
	if rec := turn(t, s, Request{ConversationID: &gone, Message: "q"}); rec.find("done") == nil {
		t.Errorf("events %s", rec.names())
	}
}

func TestBudget(t *testing.T) {
	p := llmtest.New("anthropic", llmtest.Reply{Text: "Hi.", Usage: llm.Usage{OutputTokens: 1000}})
	store := newMemStore()
	s := newService(t, store, Config{BudgetMicros: 4000, Prices: map[string]Price{"anthropic": {Input: 1, Output: 5}}}, p)
	turn(t, s, Request{Message: "q"})
	if _, err := s.Start(context.Background(), Request{Message: "q"}); !errors.Is(err, ErrResting) {
		t.Errorf("start = %v, want ErrResting", err)
	}
}

func TestProviderChoice(t *testing.T) {
	a := llmtest.New("anthropic", llmtest.Reply{Text: "A."})
	g := llmtest.New("gemini", llmtest.Reply{Text: "G."})
	s := newService(t, newMemStore(), Config{Default: "anthropic"}, a, g)
	if p := turn(t, s, Request{Message: "q", Provider: "gemini"}).find("done")["provider"]; p != "gemini" {
		t.Errorf("picked %v", p)
	}
	if p := turn(t, s, Request{Message: "q"}).find("done")["provider"]; p != "anthropic" {
		t.Errorf("default %v", p)
	}
	if _, err := s.Start(context.Background(), Request{Message: "q", Provider: "openai"}); !errors.Is(err, ErrUnknownProvider) {
		t.Errorf("unknown provider: %v", err)
	}
	if _, err := New(nil, nil, nil, Config{}, nil); err != nil {
		t.Errorf("no providers: %v", err)
	}
	if s, _ := New(nil, nil, nil, Config{}, nil); s != nil {
		if _, err := s.Start(context.Background(), Request{Message: "q"}); !errors.Is(err, ErrNoProvider) {
			t.Errorf("start with none: %v", err)
		}
	}
}

func TestAppendSummaryKeepsNewestTurns(t *testing.T) {
	s := ""
	for i := 0; i < 100; i++ {
		s = appendSummary(s, strings.Repeat("q", 100), strings.Repeat("a", 100))
	}
	if len(s) > maxSummaryChars || !strings.HasPrefix(s, "User: ") {
		t.Errorf("len %d, starts %q", len(s), s[:10])
	}
}
