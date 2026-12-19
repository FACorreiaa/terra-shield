package viina

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"sort"
	"strconv"
	"time"
)

// Control codes, one byte per place per day. VIINA writes UA, RU and
// CONTESTED; an empty cell is "no reading".
const (
	none      byte = 0
	ukraine   byte = 'U'
	russia    byte = 'R'
	contested byte = 'C'
)

// WindowDays is how many published days the layer reports. Each is
// measured against the published day before it, so WindowDays+1 days are
// read.
const WindowDays = 7

// reading is one place on one day, as the two maps option A uses (ADR 43):
// DeepStateMap's and UAControlMap's columns as VIINA codes them.
type reading struct {
	place int64
	date  int // YYYYMMDD
	dsm   byte
	ucm   byte
}

// Table is the parsed slice of a control file: every reading on or after
// a cut-off date, and the release it came from.
type Table struct {
	Version  string // vcontrol_version, the release
	readings []reading
	Skipped  int // rows whose place id did not parse
}

// Columns of the control_latest_<year>.csv files (GeoNames places).
var header = []string{"geonameid", "date", "status_wiki", "status_boost", "status_dsm", "status_isw", "status_ucm", "distfront_ucm", "status", "vcontrol_version"}

const (
	colPlace   = 0
	colDate    = 1
	colDSM     = 4
	colUCM     = 6
	colVersion = 9
)

var errHeader = errors.New("viina: unexpected control file header")

// ParseControl reads a control CSV and keeps the readings dated on or
// after from (YYYYMMDD). The files are 800 MB and more a year, so it
// streams and keeps only what the window needs. Rows are split by hand:
// the file has no quoted fields, and encoding/csv is several times slower
// over twelve million rows.
func ParseControl(r io.Reader, from int, t *Table) error {
	br := bufio.NewReaderSize(r, 1<<20)
	line, err := readLine(br)
	if err != nil {
		return fmt.Errorf("viina: read header: %w", err)
	}
	if string(line) != joinHeader() {
		return fmt.Errorf("%w: %q", errHeader, line)
	}
	fromKey := []byte(strconv.Itoa(from))
	var f [10][]byte
	for {
		line, err := readLine(br)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("viina: read control file: %w", err)
		}
		if !split(line, &f) {
			return fmt.Errorf("viina: control row with the wrong number of fields: %q", line)
		}
		// Dates are YYYYMMDD, so byte order is date order.
		if len(f[colDate]) != 8 || bytes.Compare(f[colDate], fromKey) < 0 {
			continue
		}
		id, ok := placeID(f[colPlace])
		if !ok {
			t.Skipped++
			continue
		}
		d, err := strconv.Atoi(string(f[colDate]))
		if err != nil {
			return fmt.Errorf("viina: bad date %q", f[colDate])
		}
		if v := string(f[colVersion]); v > t.Version {
			t.Version = v
		}
		t.readings = append(t.readings, reading{place: id, date: d, dsm: code(f[colDSM]), ucm: code(f[colUCM])})
	}
}

// placeID reads a GeoNames id. One place in 2026 is written "7e+05"
// (700000, which the tessellation has), so a whole number in float form is
// accepted too.
func placeID(b []byte) (int64, bool) {
	if id, err := strconv.ParseInt(string(b), 10, 64); err == nil {
		return id, id > 0
	}
	v, err := strconv.ParseFloat(string(b), 64)
	if err != nil || v != math.Trunc(v) || v <= 0 || v > 1<<53 {
		return 0, false
	}
	return int64(v), true
}

func joinHeader() string {
	var b bytes.Buffer
	for i, h := range header {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(h)
	}
	return b.String()
}

// readLine returns the next line without its line ending.
func readLine(br *bufio.Reader) ([]byte, error) {
	line, err := br.ReadSlice('\n')
	if errors.Is(err, bufio.ErrBufferFull) {
		return nil, errors.New("viina: control row longer than 1 MiB")
	}
	if len(line) == 0 && err != nil {
		return nil, err
	}
	line = bytes.TrimRight(line, "\r\n")
	return line, nil
}

func split(line []byte, f *[10][]byte) bool {
	for i := range f {
		j := bytes.IndexByte(line, ',')
		if i == len(f)-1 {
			if j >= 0 {
				return false
			}
			f[i] = line
			return true
		}
		if j < 0 {
			return false
		}
		f[i], line = line[:j], line[j+1:]
	}
	return true
}

func code(b []byte) byte {
	switch string(b) {
	case "UA":
		return ukraine
	case "RU":
		return russia
	case "CONTESTED":
		return contested
	}
	return none
}

// Day is one published day of the window.
type Day struct {
	Date      time.Time
	ToRussia  []int64
	ToUkraine []int64
}

// Changes is what the layer serves, before areas and shapes.
type Changes struct {
	Version string
	Newest  time.Time
	Days    []Day // oldest first
	// Holds has one byte per window day, aligned with Days: R or U where
	// both maps agree, C where either says contested or the two differ.
	// Only places that are not U on every day are listed.
	Holds map[int64]string
}

// Places is every place the layer refers to: Holds' keys and every
// changed place (a place that moved to Ukraine on the first day and stayed
// is in Days but not in Holds).
func (c *Changes) Places() []int64 {
	set := map[int64]bool{}
	for id := range c.Holds {
		set[id] = true
	}
	for _, d := range c.Days {
		for _, id := range d.ToRussia {
			set[id] = true
		}
		for _, id := range d.ToUkraine {
			set[id] = true
		}
	}
	out := make([]int64, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// keep drops every place for which ok is false.
func (c *Changes) keep(ok func(int64) bool) {
	for id := range c.Holds {
		if !ok(id) {
			delete(c.Holds, id)
		}
	}
	for i := range c.Days {
		c.Days[i].ToRussia = slices.DeleteFunc(c.Days[i].ToRussia, func(id int64) bool { return !ok(id) })
		c.Days[i].ToUkraine = slices.DeleteFunc(c.Days[i].ToUkraine, func(id int64) bool { return !ok(id) })
	}
}

var errTooFewDays = errors.New("viina: fewer than two published days")

// Compute finds the changes over the newest WindowDays published days.
//
// Option A (owner, 2026-12-19; ADR 43): a place changed hands on day d when
// DeepStateMap and UAControlMap, as VIINA codes them, agree on it on d,
// and the last day before d on which they agreed they said something else.
// A move by one map alone is not a change: it is counted on the day the
// other map follows. VIINA's own majority `status` is not used: in
// September to December 2026, 92% of its changes reverted within two
// weeks, against none of DeepStateMap's.
func Compute(t *Table) (*Changes, error) {
	dates := map[int]bool{}
	byPlace := map[int64][]reading{}
	for _, r := range t.readings {
		dates[r.date] = true
		byPlace[r.place] = append(byPlace[r.place], r)
	}
	if len(dates) < 2 {
		return nil, errTooFewDays
	}
	all := make([]int, 0, len(dates))
	for d := range dates {
		all = append(all, d)
	}
	sort.Slice(all, func(i, j int) bool { return all[i] < all[j] })
	index := make(map[int]int, len(all))
	for i, d := range all {
		index[d] = i
	}
	first := max(1, len(all)-WindowDays) // window days; all[first-1] is the baseline

	c := &Changes{Version: t.Version, Newest: day(all[len(all)-1]), Holds: map[int64]string{}}
	for i := first; i < len(all); i++ {
		c.Days = append(c.Days, Day{Date: day(all[i])})
	}

	agreed := make([]byte, len(all))
	for id, rs := range byPlace {
		clear(agreed)
		for _, r := range rs {
			if r.dsm != none && r.dsm == r.ucm {
				agreed[index[r.date]] = r.dsm
			}
		}
		var last byte
		holds := make([]byte, 0, len(all)-first)
		notUkraine := false
		for i, a := range agreed {
			if i >= first {
				if (a == russia || a == ukraine) && last != none && a != last {
					d := &c.Days[i-first]
					switch a {
					case russia:
						d.ToRussia = append(d.ToRussia, id)
					case ukraine:
						d.ToUkraine = append(d.ToUkraine, id)
					}
				}
				h := a
				if h == none {
					h = contested // the maps differ, or one has no reading
				}
				holds = append(holds, h)
				notUkraine = notUkraine || h != ukraine
			}
			if a == russia || a == ukraine { // both saying contested moves nothing
				last = a
			}
		}
		if notUkraine {
			c.Holds[id] = string(holds)
		}
	}
	for i := range c.Days {
		sortIDs(c.Days[i].ToRussia)
		sortIDs(c.Days[i].ToUkraine)
	}
	return c, nil
}

func sortIDs(s []int64) { sort.Slice(s, func(i, j int) bool { return s[i] < s[j] }) }

func day(d int) time.Time {
	return time.Date(d/10000, time.Month(d/100%100), d%100, 0, 0, 0, 0, time.UTC)
}
