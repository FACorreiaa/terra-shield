package tools

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"shield/internal/domain"
)

// Mentions finds the events an answer talks about when the model pointed
// at none of them (ADR 40). It only chooses among events the tools
// returned, so it can cite a neighbor but never an invented event.
//
// Two things in an answer identify an event:
//   - its place: the place in the title, with the magnitude for an
//     earthquake. A conflict's place is in its summary (its title is the
//     two sides) and needs its day on the same line: places are attacked
//     often;
//   - its times: both its start and its last update, which the prompt tells
//     the model to copy exactly.
//
// Place names are compared loosely, since an answer in another language
// spells them its own way: Kriti, Crete, Creta.

const (
	// maxMentions: an answer that seems to name more than this is being
	// matched on something too common, and cites nothing.
	maxMentions = 12
	// maxSameTimes: warnings issued in one batch share both times, which
	// then identify none of them.
	maxSameTimes = 3
)

var (
	clockPattern = regexp.MustCompile(`(?:\b|T)([01]?\d|2[0-3]):([0-5]\d)\b`) // also 2026-12-02T21:59:00Z
	quakePattern = regexp.MustCompile(`^M (-?\d+(?:\.\d+)?) - (?:\d+ km [NSEW]{1,3} of )?(.+)$`)
)

// mentions returns the ids of the events answer names, in the order it
// names them.
func mentions(answer string, events []domain.AgentEvent) []string {
	words := splitWords(answer)
	clocks := map[string]int{}
	for _, m := range clockPattern.FindAllStringSubmatchIndex(answer, -1) {
		c := answer[m[2]:m[3]] + ":" + answer[m[4]:m[5]]
		if len(c) == 4 {
			c = "0" + c
		}
		if _, ok := clocks[c]; !ok {
			clocks[c] = m[0]
		}
	}
	sameTimes := map[string]int{}
	for i := range events {
		sameTimes[timesKey(&events[i])]++
	}

	type hit struct {
		id string
		at int
	}
	var hits []hit
	for i := range events {
		e := &events[i]
		at := placeAt(words, clocks, e)
		if at < 0 {
			at = timesAt(clocks, e, sameTimes[timesKey(e)])
		}
		if at >= 0 {
			hits = append(hits, hit{e.ID, at})
		}
	}
	if len(hits) > maxMentions {
		return nil
	}
	slices.SortStableFunc(hits, func(a, b hit) int { return cmp.Compare(a.at, b.at) })
	out := make([]string, 0, len(hits))
	for _, h := range hits {
		out = append(out, h.id)
	}
	return out
}

func clock(t time.Time) string { return t.UTC().Format("15:04") }

func timesKey(e *domain.AgentEvent) string {
	if e.StartedAt == nil {
		return ""
	}
	return clock(*e.StartedAt) + " " + clock(e.UpdatedAt)
}

// timesAt is where the answer gives both of the event's times, or -1.
func timesAt(clocks map[string]int, e *domain.AgentEvent, same int) int {
	if e.StartedAt == nil || same > maxSameTimes || clock(*e.StartedAt) == clock(e.UpdatedAt) {
		return -1
	}
	_, started := clocks[clock(*e.StartedAt)]
	at, updated := clocks[clock(e.UpdatedAt)]
	if !started || !updated {
		return -1
	}
	return at
}

// placeAt is where the answer names one of the event's places, or -1.
func placeAt(words []word, clocks map[string]int, e *domain.AgentEvent) int {
	title, quake := e.Title, false
	if m := quakePattern.FindStringSubmatch(title); m != nil {
		if !slices.ContainsFunc(words, func(w word) bool { return strings.TrimPrefix(w.text, "m") == m[1] }) {
			return -1
		}
		title, quake = m[2], true
	}
	for _, p := range places(e.Type, title, e.Summary) {
		for from := 0; ; {
			i := find(words, p.words, from)
			if i < 0 {
				break
			}
			from = i + 1
			if e.Type == domain.TypeConflict && !dayInLine(words, i, e.StartedAt) {
				continue
			}
			// "North East Aegean" and "Aegean Sea" share only a word: ask
			// for the event's own update time as well.
			if _, ok := clocks[clock(e.UpdatedAt)]; p.partial && !quake && (!ok || e.UpdatedAt.IsZero()) {
				continue
			}
			return words[i].at
		}
	}
	return -1
}

// dayInLine reports whether the line of words[i] gives at's day of the
// month within a few words of it.
func dayInLine(words []word, i int, at *time.Time) bool {
	if at == nil {
		return false
	}
	day := at.UTC().Day()
	for _, w := range words[max(0, i-8):min(len(words), i+9)] {
		if w.line == words[i].line && (w.text == strconv.Itoa(day) || w.text == at.UTC().Format("02")) {
			return true
		}
	}
	return false
}

// placeName is one name in a title. partial: the title says which side of it
// ("West Makedonia"), and that word, which translates, is not compared.
type placeName struct {
	words   []string
	partial bool
}

var titlePlace = regexp.MustCompile(`(?i)^(?:.*(?: · |: | warning for | warning\. | in [a-z]+ - )|volcanic ash from |wildfire )(.+)$`)

// places are the names in a title that stand for its place. A title that
// names only a country ("Flood in Indonesia") has none: the answer names
// the country for many reasons.
func places(typ domain.EventType, title, summary string) []placeName {
	parts := []string(nil)
	switch {
	case typ == domain.TypeConflict:
		parts = strings.Split(summary, ", ")[:1] // the rest is the district or region
	case countryTitle.MatchString(title):
		return nil
	default:
		if m := titlePlace.FindStringSubmatch(title); m != nil {
			title = m[1]
		}
		parts = strings.Split(title, ", ")
		switch typ {
		case domain.TypeEarthquake, domain.TypeVolcano, domain.TypeVolcanicAsh, domain.TypeWildfire:
			parts = parts[:1] // the rest is the country or state
		}
	}
	var out []placeName
	for _, part := range parts {
		var p placeName
		n := 0
		for _, w := range splitWords(part) {
			switch {
			case sideWords[w.text]:
				p.partial = true
			case typ == domain.TypeTropicalCyclone && stormWords[w.text]:
			case !commonWords[w.text] && len(w.text) > 2:
				p.words = append(p.words, w.text)
				n += len(w.text)
			}
		}
		if n >= 4 {
			out = append(out, p)
		}
	}
	return out
}

var countryTitle = regexp.MustCompile(`^[A-Z][a-z]+ in [A-Z]`)

func wordSet(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

var (
	sideWords = wordSet(`north south east west northern southern eastern western central northeast northwest southeast southwest`)
	// stormWords change over a cyclone's life and between agencies; its name
	// does not.
	stormWords = wordSet(`tropical subtropical cyclone storm depression typhoon hurricane super severe cyclonic`)
	// commonWords say what, not where.
	commonWords = wordSet(`island islands region province county counties municipality district raion city town village community
		settlement settlements area areas parts range volcano seamount coast coastal mountains valley beaches sea
		and the of near from in on for more direction del des der den und les las los`)
)

type word struct {
	text  string // folded
	at    int    // byte offset
	line  int
	upper bool
}

func splitWords(s string) []word {
	var out []word
	start, line := -1, 0
	flush := func(end int) {
		if start >= 0 {
			raw := strings.Trim(s[start:end], ".")
			first, _ := utf8.DecodeRuneInString(raw)
			if f := fold(raw); f != "" {
				out = append(out, word{f, start, line, unicode.IsUpper(first)})
			}
			start = -1
		}
	}
	for i, r := range s {
		if unicode.IsLetter(r) && !unicode.Is(unicode.Lm, r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r) || (r == '.' && start >= 0) {
			if start < 0 {
				start = i
			}
			continue
		}
		flush(i)
		if r == '\n' {
			line++
		}
	}
	flush(len(s))
	return out
}

// fold drops case and accents.
func fold(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	out, _, err := transform.String(t, strings.ToLower(s))
	if err != nil {
		return strings.ToLower(s)
	}
	return letters.Replace(out)
}

// find is the index, at from or after it, where words has every word of
// name within a short run, or -1. One of them must be capitalized: a place
// is, and "orange alert" does not name Orange County.
func find(words []word, name []string, from int) int {
	for i := from; i < len(words); i++ {
		if !sameName(words[i], name[0]) {
			continue
		}
		next, upper := 1, words[i].upper
		for j := i + 1; j < len(words) && j <= i+3*len(name) && next < len(name); j++ {
			if sameName(words[j], name[next]) {
				next++
				upper = upper || words[j].upper
			}
		}
		if next == len(name) && upper {
			return i
		}
	}
	return -1
}

// sameName compares a word of the answer with one of a place name: equal,
// or a capitalized word with the same consonants and nearly the same
// spelling.
func sameName(w word, name string) bool {
	if w.text == name {
		return true
	}
	if d := len(w.text) - len(name); !w.upper || len(name) < 5 || len(w.text) < 5 || d < -1 || d > 1 { // Niger, Nigeria
		return false
	}
	a, b := phonetic(w.text), phonetic(name)
	return consonants(a) == consonants(b) && len(consonants(a)) >= 3 && distance(a, b) <= 2
}

var (
	sounds  = strings.NewReplacer("ph", "f", "ch", "k", "c", "k", "q", "k", "y", "i", "w", "v")
	letters = strings.NewReplacer("ł", "l", "ø", "o", "ß", "ss", "æ", "ae", "đ", "d", "ı", "i")
)

func phonetic(s string) string { return sounds.Replace(s) }

func consonants(s string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune("aeiou", r) {
			return -1
		}
		return r
	}, s)
}

// distance is the Levenshtein distance.
func distance(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		diag := prev[0]
		prev[0] = i
		for j := 1; j <= len(b); j++ {
			d := diag
			if a[i-1] != b[j-1] {
				d = min(diag, prev[j], prev[j-1]) + 1
			}
			diag, prev[j] = prev[j], d
		}
	}
	return prev[len(b)]
}
