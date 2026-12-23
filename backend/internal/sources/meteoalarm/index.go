package meteoalarm

import (
	"context"
	"encoding/xml"
	"fmt"
	"slices"
	"strings"
	"time"

	"shield/internal/domain"
)

// A country's index is its Atom feed: one short entry per warning and area,
// without the green ones. All 37 were 3.9 MB together on 2026-12-23, against
// about 65 MB of full feeds. An index lists only warnings that start today
// or tomorrow, so it says when to read a full feed but never replaces it:
// fullEvery finds the later ones (57 of 318 warnings on 2026-12-23).

// fullEvery is how long a full feed may go unread while its index stays the
// same. With the poll that reads it, a later warning still arrives within
// the 10 minutes MeteoAlarm's terms allow.
const fullEvery = 2 * PollInterval

// slowFullEvery replaces fullEvery for a feed too large for that pace, by
// ISO2. The Dutch feed sends 39 MB each time, uncompressed and with no
// validators. Only a warning that starts after tomorrow can arrive this
// late; the index reports the others.
var slowFullEvery = map[string]time.Duration{"NL": 30 * time.Minute}

// lastRead is a stored full read: the index seen just before it, and when.
type lastRead struct {
	index string
	at    time.Time
}

// atomIndex keeps what identifies each entry. An updated warning is a new
// entry with a new id. Requiring Atom's root element keeps an error page
// from reading as an index with no warnings.
type atomIndex struct {
	XMLName xml.Name `xml:"http://www.w3.org/2005/Atom feed"`
	IDs     []string `xml:"entry>id"`
}

// index returns a value that changes when the warnings c's index lists do,
// whatever their order.
func (s *Source) index(ctx context.Context, c Country) (string, error) {
	resp, err := s.client.Get(ctx, s.indexBase+c.Slug, domain.Validators{})
	if err != nil {
		return "", err
	}
	var feed atomIndex
	if err := xml.Unmarshal(resp.Body, &feed); err != nil {
		return "", fmt.Errorf("parse index: %w", err)
	}
	slices.Sort(feed.IDs)
	return strings.Join(slices.Compact(feed.IDs), "\n"), nil
}

// due reports whether c's full feed must be read now: never read since the
// start, a changed index, or unread for too long. Without an index nothing
// says that a feed is unchanged, so even a large one is read at the normal
// pace. Polls drift by seconds, so half an interval early counts as due.
func (s *Source) due(c Country, index string, indexErr error, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	last, ok := s.reads[c.ISO2]
	if !ok {
		return true
	}
	every := fullEvery
	if indexErr == nil {
		if index != last.index {
			return true
		}
		if slow, ok := slowFullEvery[c.ISO2]; ok {
			every = slow
		}
	}
	return now.Sub(last.at) >= every-PollInterval/2
}

// noteRead records a stored full read of c, the nth country. The first one
// after a start is dated a poll back for every other country, so that the
// scheduled reads of all countries do not fall in the same poll.
func (s *Source) noteRead(c Country, n int, index string, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.reads[c.ISO2]; !ok {
		now = now.Add(-time.Duration(n%2) * PollInterval)
	}
	s.reads[c.ISO2] = lastRead{index: index, at: now}
}
