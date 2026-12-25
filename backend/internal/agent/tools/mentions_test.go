package tools

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"shield/internal/domain"
)

func at(s string) time.Time {
	t, err := time.Parse("2006-01-02 15:04", "2026-12-"+s)
	if err != nil {
		panic(err)
	}
	return t
}

func ev(id string, typ domain.EventType, title, started, updated string) domain.AgentEvent {
	s := at(started)
	return domain.AgentEvent{ID: id, Type: typ, Title: title, StartedAt: &s, UpdatedAt: at(updated)}
}

func TestMentions(t *testing.T) {
	attack := func(id, where, day string) domain.AgentEvent {
		e := ev(id, domain.TypeConflict, "Government of Russia (Soviet Union) – Government of Ukraine", day+" 00:00", day+" 00:00")
		e.Summary = where
		return e
	}
	greece := []domain.AgentEvent{
		ev("kriti", domain.TypeStorm, "Orange warning for Kriti", "03 04:00", "02 14:35"),
		ev("kyklades", domain.TypeStorm, "Yellow warning for Kyklades", "02 21:59", "02 14:44"),
		ev("makedonia", domain.TypeStorm, "Yellow warning for West Makedonia", "02 21:59", "02 12:06"),
		ev("quake", domain.TypeEarthquake, "M 3.0 - Crete, Greece", "02 21:10", "02 21:32"),
	}
	quakes := []domain.AgentEvent{
		ev("tobelo", domain.TypeEarthquake, "M 5.4 - 192 km NW of Tobelo, Indonesia", "02 20:07", "02 22:13"),
		ev("tobelo2", domain.TypeEarthquake, "M 5.2 - 171 km NW of Tobelo, Indonesia", "02 15:59", "02 16:16"),
		ev("tonga", domain.TypeEarthquake, "M 5.1 - 166 km SSW of ‘Ohonua, Tonga", "02 11:00", "02 11:20"),
	}
	attacks := []domain.AgentEvent{
		attack("kram8", "in Kramatorsk", "08"),
		attack("kram29", "Kramatorsk raion", "29"),
		attack("dnipro", "Dnipro train station, Dnipro town", "29"),
		attack("bilenki", "in Bilenki, Zaporizhzhia region", "29"),
	}
	others := []domain.AgentEvent{
		ev("flood", domain.TypeFlood, "Flood in Indonesia", "01 01:00", "02 23:03"),
		ev("fires", domain.TypeWildfire, "Wildfire in South Sudan, Sudan", "01 00:00", "02 00:16"),
		ev("kalmaegi", domain.TypeTropicalCyclone, "Tropical cyclone KALMAEGI-26", "01 00:00", "02 18:00"),
		ev("nc", domain.TypeFlood, "Flood Warning: Greene, NC, Lenoir, NC, Pitt, NC", "02 01:23", "03 00:41"),
		ev("namur", domain.TypeHeavyRain, "Yellow warning for rain in Belgium - Namur", "02 10:00", "02 09:00"),
	}
	orange := []domain.AgentEvent{ev("orange", domain.TypeFlood, "Flood Warning: Orange, FL", "02 10:00", "02 09:00")}
	for _, c := range []struct {
		name, answer string
		events       []domain.AgentEvent
		want         string
	}{
		{"another spelling", "An orange storm warning covers Crete from 04:00 UTC.", greece, "kriti"},
		{"another language", "Há avisos para Creta e para as Cíclades.", greece, "kriti kyklades"},
		{"translated name, by its update time", "Aviso amarelo para a Macedónia Ocidental (atualizado às 12:06 UTC).", greece, "makedonia"},
		{"a quake needs its magnitude", "An M 3.0 earthquake was felt in Crete.", greece, "kriti quake"},
		{"two quakes near one place", "The largest was the M5.4 near Tobelo.", quakes, "tobelo"},
		{"both times", "It began at 11:00 UTC; USGS last updated it at 11:20 UTC.", quakes, "tonga"},
		{"both times, as the data writes them", "Started 2026-12-02T11:00:00Z, updated 2026-12-02T11:20:00Z.", quakes, "tonga"},
		{"a shared word and a shared start", "M 2.6 in the Aegean Sea. A wind warning for the Cyclades starts 21:59 UTC.", []domain.AgentEvent{ev("ne", domain.TypeWind, "Yellow warning for North East Aegean Islands", "02 21:59", "02 14:47")}, ""},
		{"one time is not enough", "Data as of 11:20 UTC.", quakes, ""},
		{"an attack needs its day, on its line", "- Dnipro train station (29 Dec): 15 deaths\n- Kramatorsk (8 Dec): 33 deaths\n- Zaporizhzhia, 29 Dec", attacks, "dnipro kram8"},
		{"death totals name no event", "In the past 90 days: about 1,200 deaths at mapped places in Ukraine, and about 15,500 more with no exact place (UCDP).", attacks, ""},
		{"a country names no event", "Indonesia and Sudan have several active events.", others, ""},
		{"a cyclone by name", "Typhoon Kalmaegi is east of Luzon.", others, "kalmaegi"},
		{"order of the answer", "Rain in Namur. Flooding in Lenoir County.", others, "namur nc"},
		{"a color is not a county", "An orange alert is in force.", orange, ""},
		{"the county", "Flooding in Orange County.", orange, "orange"},
		{"another country's name", "Floods across Nigeria.", []domain.AgentEvent{ev("niger", domain.TypeFlood, "Flooding · Niger", "01 00:00", "01 01:00")}, ""},
		{"nothing", "I can only help with hazards and the map.", slices.Concat(greece, quakes, attacks, others), ""},
	} {
		if got := strings.Join(mentions(c.answer, c.events), " "); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestMentionsOfTooManyCiteNothing(t *testing.T) {
	var events []domain.AgentEvent
	for i := range maxMentions + 1 {
		events = append(events, ev(fmt.Sprint(i), domain.TypeStorm, "Yellow warning for Kyklades", "02 21:59", "02 14:44"))
	}
	if got := mentions("Warnings cover the Kyklades.", events); len(got) != 0 {
		t.Errorf("cited %d", len(got))
	}
	if got := mentions("Warnings cover the Kyklades.", events[1:]); len(got) != maxMentions {
		t.Errorf("cited %d, want %d", len(got), maxMentions)
	}
}

func TestCitationsAcrossTurns(t *testing.T) {
	crete := ev("11111111-1111-4111-8111-111111111111", domain.TypeStorm, "Orange warning for Kriti", "03 04:00", "02 14:35")
	tokyo := ev("22222222-2222-4222-8222-222222222222", domain.TypeFlood, "Flood Warning: Tokyo", "02 04:00", "02 15:35")
	r := newRegistry(t, &stubs{})
	newTurn := func() *Turn {
		turn := NewTurn([]string{"event.open"}, func(Action) error { return nil }, crete)
		turn.cite(tokyo)
		return turn
	}
	cites := func(turn *Turn, answer string) string { return strings.Join(turn.Citations(answer), " ") }

	turn := newTurn()
	run(t, r, turn, "event_open", `{"id":"`+crete.ID+`"}`)
	if got := cites(turn, "Opened it. Tokyo has one too."); got != crete.ID {
		t.Errorf("opened an earlier event: %q", got)
	}
	turn = newTurn()
	run(t, r, turn, "event_open", `{"id":"33333333-3333-4333-8333-333333333333"}`)
	if got := cites(turn, "Opened it."); got != "" {
		t.Errorf("an id no tool returned was cited: %q", got)
	}
	if got := cites(newTurn(), "Warnings for Crete and Tokyo."); got != tokyo.ID {
		t.Errorf("this turn's events come first: %q", got)
	}
	if got := cites(newTurn(), "The warning for Crete still holds."); got != crete.ID {
		t.Errorf("an earlier event named again: %q", got)
	}
}

func TestEventsAreBoundedNewestLast(t *testing.T) {
	var earlier []domain.AgentEvent
	for i := range maxRemembered {
		earlier = append(earlier, ev(fmt.Sprint("e", i), domain.TypeFlood, "Flood", "01 00:00", "01 00:00"))
	}
	turn := NewTurn(nil, nil, earlier...)
	turn.cite(domain.AgentEvent{ID: "new"}, domain.AgentEvent{ID: "e5"}, domain.AgentEvent{})
	got := turn.Events()
	if len(got) != maxRemembered || got[len(got)-2].ID != "new" || got[0].ID != "e1" {
		t.Errorf("%d events, first %s, last two %s %s", len(got), got[0].ID, got[len(got)-2].ID, got[len(got)-1].ID)
	}
	if last := got[len(got)-1]; last.ID != "e5" || last.StartedAt == nil {
		t.Errorf("a record without times replaced a fuller one: %+v", last)
	}
	if len(earlier) != maxRemembered || earlier[5].ID != "e5" {
		t.Error("the stored events were changed in place")
	}
}
