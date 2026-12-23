package meteoalarm

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"shield/internal/domain"
	"shield/internal/ingest"
)

// atom is an index as MeteoAlarm writes it, cut to what matters: the
// feed's own id and updated time change on every request.
func atom(at time.Time, ids ...string) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom" xmlns:cap="urn:oasis:names:tc:emergency:cap:1.2"><id>feed</id><updated>%s</updated>`, at.Format(time.RFC3339Nano))
	for _, id := range ids {
		fmt.Fprintf(&b, `<entry><cap:identifier>x</cap:identifier><id>https://feeds.meteoalarm.org/%s?index_info=0&amp;index_area=0</id></entry>`, id)
	}
	b.WriteString(`</feed>`)
	return b.String()
}

// stubFeeds serves one country's index and an empty full feed, and counts
// the full reads.
type stubFeeds struct {
	now       time.Time
	ids       []string
	indexBody string // overrides ids
	indexFail bool
	fullFail  bool
	full      int
}

func (f *stubFeeds) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/index-") {
		switch {
		case f.indexFail:
			w.WriteHeader(http.StatusBadGateway)
		case f.indexBody != "":
			_, _ = w.Write([]byte(f.indexBody))
		default:
			_, _ = w.Write([]byte(atom(f.now, f.ids...)))
		}
		return
	}
	f.full++
	if f.fullFail {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	_, _ = w.Write([]byte(`{"warnings": []}`))
}

// poll moves the clock by after, polls, and returns whether the full feed
// was read.
func (f *stubFeeds) poll(t *testing.T, s *Source, after time.Duration) (bool, error) {
	t.Helper()
	f.now = f.now.Add(after)
	before := f.full
	_, err := s.Poll(t.Context(), domain.Validators{})
	return f.full > before, err
}

func newStub(t *testing.T, c Country) (*stubFeeds, *Source) {
	t.Helper()
	f := &stubFeeds{now: recordedAt, ids: []string{"a", "b"}}
	s, _ := newTestSource(t, f.ServeHTTP, c)
	s.now = func() time.Time { return f.now }
	return f, s
}

func TestFullFeedIsReadWhenItsIndexChanges(t *testing.T) {
	f, s := newStub(t, Country{"NL", "netherlands"})
	steps := []struct {
		name string
		ids  []string
		read bool
	}{
		{"first poll after a start", []string{"a", "b"}, true},
		{"unchanged", []string{"a", "b"}, false},
		{"reordered, one listed twice", []string{"b", "a", "b"}, false},
		{"a new warning", []string{"a", "b", "c"}, true},
		{"unchanged again", []string{"a", "b", "c"}, false},
		{"one ended", []string{"b", "c"}, true},
		{"all ended", nil, true},
		{"still none", nil, false},
	}
	for _, st := range steps {
		f.ids = st.ids
		read, err := f.poll(t, s, PollInterval)
		if err != nil {
			t.Fatalf("%s: %v", st.name, err)
		}
		if read != st.read {
			t.Errorf("%s: full feed read %v, want %v", st.name, read, st.read)
		}
	}
}

// An index leaves out warnings that start after tomorrow, so a full feed is
// read on a schedule too, even when polls come a few seconds early.
func TestFullFeedIsReadOnSchedule(t *testing.T) {
	for _, tc := range []struct {
		country Country
		every   int // polls
	}{
		{Country{"BE", "belgium"}, 2},
		{Country{"NL", "netherlands"}, 10},
	} {
		f, s := newStub(t, tc.country)
		var got []int
		for i := range 21 {
			read, err := f.poll(t, s, PollInterval-2*time.Second)
			if err != nil {
				t.Fatal(err)
			}
			if read {
				got = append(got, i)
			}
		}
		var want []int
		for i := 0; i < 21; i += tc.every {
			want = append(want, i)
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s: full reads at polls %v, want %v", tc.country.ISO2, got, want)
		}
	}
}

// After the first poll, the scheduled reads are spread over two polls.
func TestScheduledReadsAreSpread(t *testing.T) {
	f := &stubFeeds{now: recordedAt}
	s, _ := newTestSource(t, f.ServeHTTP,
		Country{"AT", "austria"}, Country{"BE", "belgium"}, Country{"BG", "bulgaria"},
		Country{"HR", "croatia"}, Country{"CY", "cyprus"}, Country{"CZ", "czechia"})
	s.now = func() time.Time { return f.now }
	var got []int
	for range 5 {
		before := f.full
		if _, err := f.poll(t, s, PollInterval); err != nil {
			t.Fatal(err)
		}
		got = append(got, f.full-before)
	}
	if fmt.Sprint(got) != "[6 3 3 3 3]" {
		t.Errorf("full reads per poll %v, want 6 and then 3 each", got)
	}
}

// A failed full read is not remembered: the next poll tries again.
func TestFailedFullReadIsRetried(t *testing.T) {
	f, s := newStub(t, Country{"NL", "netherlands"})
	if _, err := f.poll(t, s, 0); err != nil {
		t.Fatal(err)
	}
	f.ids, f.fullFail = []string{"c"}, true
	if read, err := f.poll(t, s, PollInterval); !read || err == nil {
		t.Fatalf("read %v, err %v; want a failed read", read, err)
	}
	f.fullFail = false
	if read, err := f.poll(t, s, PollInterval); !read || err != nil {
		t.Fatalf("read %v, err %v; want the read tried again", read, err)
	}
}

// Without an index, a poll that reads nothing else has checked nothing and
// fails, so the source goes stale instead of looking healthy. The full
// feeds are still read, the Dutch one at the normal pace.
func TestFailingIndex(t *testing.T) {
	for name, breakIt := range map[string]func(*stubFeeds){
		"error status":  func(f *stubFeeds) { f.indexFail = true },
		"an HTML page":  func(f *stubFeeds) { f.indexBody = `<html><body>Maintenance</body></html>` },
		"cut-off index": func(f *stubFeeds) { f.indexBody = atom(recordedAt, "a")[:150] },
	} {
		t.Run(name, func(t *testing.T) {
			f, s := newStub(t, Country{"NL", "netherlands"})
			if _, err := f.poll(t, s, 0); err != nil {
				t.Fatal(err)
			}
			breakIt(f)
			for i, wantRead := range []bool{false, true, false, true} {
				read, err := f.poll(t, s, PollInterval)
				if read != wantRead || (err == nil) != wantRead {
					t.Errorf("poll %d: read %v, err %v; want read %v and an error only without one", i, read, err, wantRead)
				}
			}
		})
	}
}

// ingest requires a poll to end before the next one starts.
func TestPollTimeoutBelowInterval(t *testing.T) {
	var s ingest.SlowSource = New(nil, nil, nil, nil)
	if d := s.PollTimeout(); d <= time.Minute || d >= PollInterval {
		t.Errorf("poll timeout %v, interval %v", d, PollInterval)
	}
}

// MeteoAlarm's terms: at most 10 minutes from publication, also for a
// warning only the scheduled read finds.
func TestPaceMeetsTheTerms(t *testing.T) {
	if worst := fullEvery + New(nil, nil, nil, nil).PollTimeout(); worst > 10*time.Minute {
		t.Errorf("a warning can wait %v", worst)
	}
}
