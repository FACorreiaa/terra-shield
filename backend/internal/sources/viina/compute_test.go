package viina

import (
	"reflect"
	"strings"
	"testing"
)

const head = "geonameid,date,status_wiki,status_boost,status_dsm,status_isw,status_ucm,distfront_ucm,status,vcontrol_version\n"

// row writes one control row; wiki, boost and the majority are deliberately
// noisy, since option A must ignore them.
func row(id, date, dsm, ucm string) string {
	return id + "," + date + ",RU,UA," + dsm + ",," + ucm + ",1.5,RU,20261218053606977543\n"
}

func table(t *testing.T, from int, rows ...string) *Table {
	t.Helper()
	var tb Table
	if err := ParseControl(strings.NewReader(head+strings.Join(rows, "")), from, &tb); err != nil {
		t.Fatal(err)
	}
	return &tb
}

func TestParseControlKeepsTheWindowAndReadsFloatIDs(t *testing.T) {
	tb := table(t, 20261210,
		row("1", "20261209", "UA", "UA"), // before the cut-off
		row("1", "20261210", "UA", "UA"),
		row("7e+05", "20261210", "UA", "UA"), // a real 2026 row: place 700000
		row("1.5", "20261210", "UA", "UA"),   // not a whole number: skipped
		row("2", "20261211", "CONTESTED", ""),
	)
	want := []reading{{1, 20261210, ukraine, ukraine}, {700000, 20261210, ukraine, ukraine}, {2, 20261211, contested, none}}
	if !reflect.DeepEqual(tb.readings, want) || tb.Skipped != 1 || tb.Version != "20261218053606977543" {
		t.Fatalf("got %+v skipped %d version %q", tb.readings, tb.Skipped, tb.Version)
	}
}

func TestParseControlRefusesAnotherLayout(t *testing.T) {
	var tb Table
	err := ParseControl(strings.NewReader("geonameid,date,status\n1,20261210,UA\n"), 0, &tb)
	if err == nil {
		t.Fatal("a changed header must fail the poll, not be read wrongly")
	}
}

func TestComputeCountsAChangeOnlyWhenBothMapsMoved(t *testing.T) {
	var rows []string
	days := []string{"20261210", "20261211", "20261212", "20261213"}
	// Place 1: DeepState moves to RU on the 11th, UAControlMap follows on
	// the 12th: one change, on the 12th; C while they differ.
	for i, d := range days {
		dsm, ucm := "UA", "UA"
		if i >= 1 {
			dsm = "RU"
		}
		if i >= 2 {
			ucm = "RU"
		}
		rows = append(rows, row("1", d, dsm, ucm))
	}
	// Place 2: back to Ukraine, both maps on the 13th.
	for i, d := range days {
		s := "RU"
		if i == 3 {
			s = "UA"
		}
		rows = append(rows, row("2", d, s, s))
	}
	// Place 3: one map flickers and returns: never a change.
	for i, d := range days {
		dsm := "UA"
		if i == 2 {
			dsm = "RU"
		}
		rows = append(rows, row("3", d, dsm, "UA"))
	}
	// Place 4: Ukrainian throughout: not listed.
	for _, d := range days {
		rows = append(rows, row("4", d, "UA", "UA"))
	}
	c, err := Compute(table(t, 0, rows...))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Days) != 3 || c.Days[0].Date.Format("2006-01-02") != "2026-12-11" || c.Newest.Format("2006-01-02") != "2026-12-13" {
		t.Fatalf("days %+v newest %v", c.Days, c.Newest)
	}
	if got := [][]int64{c.Days[0].ToRussia, c.Days[1].ToRussia, c.Days[2].ToRussia}; !reflect.DeepEqual(got, [][]int64{nil, {1}, nil}) {
		t.Errorf("to Russia by day: %v", got)
	}
	if got := [][]int64{c.Days[0].ToUkraine, c.Days[1].ToUkraine, c.Days[2].ToUkraine}; !reflect.DeepEqual(got, [][]int64{nil, nil, {2}}) {
		t.Errorf("to Ukraine by day: %v", got)
	}
	want := map[int64]string{1: "CRR", 2: "RRU", 3: "UCU"}
	if !reflect.DeepEqual(c.Holds, want) {
		t.Errorf("holds %v, want %v", c.Holds, want)
	}
	if got := c.Places(); !reflect.DeepEqual(got, []int64{1, 2, 3}) {
		t.Errorf("places %v", got)
	}
}

func TestComputeKeepsSevenDaysAndAMoveOnTheFirst(t *testing.T) {
	var rows []string
	for d := 20261201; d <= 20261212; d++ {
		s := "RU"
		if d >= 20261206 { // the first of the seven window days
			s = "UA"
		}
		rows = append(rows, row("9", itoa(d), s, s))
	}
	c, err := Compute(table(t, 0, rows...))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Days) != WindowDays || c.Days[0].Date.Day() != 6 {
		t.Fatalf("days: %d, first %v", len(c.Days), c.Days[0].Date)
	}
	if !reflect.DeepEqual(c.Days[0].ToUkraine, []int64{9}) || len(c.Holds) != 0 {
		t.Errorf("first day %+v holds %v", c.Days[0], c.Holds)
	}
	if !reflect.DeepEqual(c.Places(), []int64{9}) {
		t.Errorf("a place that changed is shaped even when it no longer holds: %v", c.Places())
	}
}

// Both maps saying contested, then the side they said before, is no
// change: the place never left that side.
func TestComputeContestedIsNotAMove(t *testing.T) {
	c, err := Compute(table(t, 0,
		row("5", "20261210", "RU", "RU"),
		row("5", "20261211", "CONTESTED", "CONTESTED"),
		row("5", "20261212", "RU", "RU"),
		row("6", "20261210", "UA", "UA"),
		row("6", "20261211", "CONTESTED", "CONTESTED"),
		row("6", "20261212", "RU", "RU"),
	))
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Days[1].ToRussia; !reflect.DeepEqual(got, []int64{6}) {
		t.Errorf("to Russia on the 12th: %v, want only place 6", got)
	}
	if c.Holds[5] != "CR" || c.Holds[6] != "CR" {
		t.Errorf("holds %v", c.Holds)
	}
}

func TestComputeNeedsTwoDays(t *testing.T) {
	if _, err := Compute(table(t, 0, row("1", "20261210", "UA", "UA"))); err == nil {
		t.Fatal("one day has nothing to compare against")
	}
}

func itoa(d int) string {
	var b [8]byte
	for i := 7; i >= 0; i-- {
		b[i] = byte('0' + d%10)
		d /= 10
	}
	return string(b[:])
}

func TestParsePlaces(t *testing.T) {
	body := []byte(`{"type":"FeatureCollection","features":[
	 {"type":"Feature","properties":{"geonameid":461727.0,"name":"Zolote"},"geometry":{"type":"MultiPolygon","coordinates":[[[[38,48],[38.1,48],[38.1,48.1],[38,48]]]]}},
	 {"type":"Feature","properties":{"geonameid":461727.0,"name":"dup"},"geometry":null}]}`)
	got, err := ParsePlaces(body)
	if err != nil || len(got) != 1 || got[0].ID != 461727 || got[0].Name != "Zolote" {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := ParsePlaces([]byte(`{"type":"FeatureCollection","features":[{"properties":{"geonameid":1.5}}]}`)); err == nil {
		t.Fatal("a fractional id is refused")
	}
}
