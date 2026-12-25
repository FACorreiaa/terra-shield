package ucdp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"shield/internal/domain"
	"shield/internal/fetch"
)

// fixture is eight real September 2026 rows with the news-source columns
// blanked.
func fixture(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/GEDEvent_v26_0_9.csv")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func byID(events []domain.Event) map[string]domain.Event {
	m := map[string]domain.Event{}
	for i := range events {
		m[events[i].SourceEventID] = events[i]
	}
	return m
}

// The fixture is eight real September 2026 rows with the news-source
// columns blanked.
func TestParse(t *testing.T) {
	events, country, err := Parse(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	m := byID(events)
	// 644962 is located only to its country (Bangladesh): kept apart, never
	// drawn. 642206 is at sea: skipped.
	want := domain.CountryDeaths{SourceEventID: "644962", Lon: 90, Lat: 24, Deaths: 1, ExpiresAt: time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)}
	if len(country) != 1 || country[0] != want {
		t.Errorf("country-level rows %+v, want %+v", country, want)
	}
	if len(events) != 6 || m["644962"].SourceEventID != "" || m["642206"].SourceEventID != "" {
		t.Fatalf("got %d events: %v", len(events), m)
	}

	mali := m["640181"]
	if mali.Type != domain.TypeConflict || mali.Kind != domain.KindObserved || mali.Severity != "extreme" ||
		mali.SourceSeverity != "105 deaths (105–150)" || mali.Title != "Government of Mali – JNIM" ||
		mali.URL != "https://ucdp.uu.se/country/432" || mali.Attrs["severityProvisional"] != true ||
		mali.Attrs["violenceType"] != "state_based" || mali.Attrs["locationPrecision"] != "exact" ||
		mali.Attrs["deathsBest"] != 105 || mali.Attrs["expiresAt"] != "2026-12-09T00:00:00Z" {
		t.Errorf("mali %+v", mali)
	}
	if !mali.ObservedAt.Equal(time.Date(2026, 9, 10, 0, 0, 0, 0, time.UTC)) || !mali.UpdatedAt.Equal(mali.ObservedAt) || !mali.StartedAt.Equal(mali.ObservedAt) {
		t.Errorf("mali dates %v %v %v", mali.StartedAt, mali.ObservedAt, mali.UpdatedAt)
	}

	if afc := m["644306"]; afc.Severity != "moderate" || afc.SourceSeverity != "7 deaths" || afc.Attrs["severityProvisional"] != nil ||
		afc.Attrs["violenceType"] != "non_state" || afc.Attrs["datePrecision"] != "days_2_6" {
		t.Errorf("afc %+v", afc)
	}
	if unnamed := m["645075"]; unnamed.Title != "Unidentified group – Civilians" || unnamed.Attrs["sideA"] != "Unidentified group" ||
		unnamed.Attrs["violenceType"] != "one_sided" || unnamed.SourceSeverity != "1 death" {
		t.Errorf("unnamed actor %+v", unnamed)
	}
	if long := m["645393"]; long.Attrs["locationPrecision"] != "admin1" || long.Attrs["datePrecision"] != "months" ||
		!long.StartedAt.Equal(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) || long.Attrs["severityProvisional"] != true {
		t.Errorf("long event %+v", long)
	}
	if summary := m["645598"]; summary.Attrs["codeStatus"] != "Check type of violence" || summary.Attrs["severityProvisional"] != true {
		t.Errorf("a nine-month summary is provisional: %+v", summary.Attrs)
	}
	if zero := m["639918"]; zero.Severity != "minor" || zero.SourceSeverity != "0 deaths (0–1)" {
		t.Errorf("zero %+v", zero)
	}
	for _, e := range events {
		for k := range e.Attrs {
			if strings.HasPrefix(strings.ToLower(k), "source") && k != "sourceCount" {
				t.Errorf("%s stores %s", e.SourceEventID, k)
			}
		}
	}
}

// Whose losses a country-level row holds, only where UCDP says so and "in
// Ukraine" would mislead: a war between states, the forces of a government
// that is not the country's own.
func TestCountryDeathsNameForeignForces(t *testing.T) {
	const russia, ukraine = "Government of Russia (Soviet Union)", "Government of Ukraine"
	const yemen = "Yemen (North Yemen)"
	row := func(violence, country, sideA, sideB string, a, b, civilians, unknown int) func(string) string {
		m := map[string]string{
			"id": "1", "latitude": "49", "longitude": "32", "date_end": "2026-11-30 00:00:00.000", "type_of_violence": violence,
			"country": country, "side_a": sideA, "side_b": sideB, "best": strconv.Itoa(a + b + civilians + unknown),
			"deaths_a": strconv.Itoa(a), "deaths_b": strconv.Itoa(b),
		}
		return func(k string) string { return m[k] }
	}
	for name, c := range map[string]struct {
		row    func(string) string
		forces string
		deaths int
	}{
		"Russia's in Ukraine":           {row("1", "Ukraine", russia, ukraine, 4152, 0, 0, 0), "Russia", 4152},
		"with others beside":            {row("1", "Ukraine", russia, ukraine, 10, 3, 5, 1), "Russia", 10},
		"the visitor is side b":         {row("1", "Ukraine", ukraine, russia, 0, 9, 0, 0), "Russia", 9},
		"the country's own government":  {row("1", yemen, "Government of "+yemen, "Forces of the Presidential Leadership Council", 3, 0, 0, 0), "", 0},
		"a group":                       {row("1", "Niger", "JNIM", "IS", 0, 7, 0, 0), "", 0},
		"several governments as a side": {row("1", "Kuwait", "Government of Kuwait", "Government of Israel, Government of United States of America", 0, 2, 0, 0), "", 0},
		"civilians only":                {row("1", "Ukraine", russia, ukraine, 0, 0, 8, 0), "", 0},
		"violence against civilians":    {row("3", "Ukraine", russia, "Civilians", 8, 0, 0, 0), "", 0},
		"fighting with no state in it":  {row("2", "Ukraine", russia, "IS", 8, 0, 0, 0), "", 0},
	} {
		d, err := countryDeaths(c.row)
		if err != nil || d.Forces != c.forces || d.ForcesDeaths != c.deaths {
			t.Errorf("%s: %q %d, %v", name, d.Forces, d.ForcesDeaths, err)
		}
	}
	bad := row("1", "Ukraine", russia, ukraine, 1, 0, 0, 0)
	if _, err := countryDeaths(func(k string) string {
		if k == "deaths_a" {
			return "many"
		}
		return bad(k)
	}); err == nil {
		t.Error("a side's deaths that are no number were accepted")
	}
}

func TestParseFailsClosed(t *testing.T) {
	good := string(fixture(t))
	header, rows, _ := strings.Cut(good, "\r\n")
	first, _, _ := strings.Cut(rows, "\r\n")
	for name, body := range map[string]string{
		"missing column": strings.Replace(header, "where_prec", "precision", 1) + "\r\n" + first,
		"bad violence":   header + "\r\n" + strings.Replace(first, ",Check deaths,1,", ",Check deaths,9,", 1),
		"short record":   header + "\r\n" + first[:200],
		"empty":          "",
	} {
		if _, _, err := Parse([]byte(body)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// UCDP subtracts events it can place from a summary event, but not always
// from its range, so the best estimate can lie outside it (GED codebook,
// "event_clarity"). Such a range says nothing: "57 deaths (26–26)" was on
// the map on 2026-12-24.
func TestSourceSeverityDropsARangeThatMissesTheEstimate(t *testing.T) {
	for _, c := range []struct {
		best, low, high int
		want            string
	}{
		{28, 3, 31, "28 deaths (3–31)"},
		{7, 7, 7, "7 deaths"},
		{57, 26, 26, "57 deaths"},
		{13, 13, 0, "13 deaths"},
		{5, 10, 0, "5 deaths"},
		{1, 2, 3, "1 death"},
	} {
		if got := deaths(c.best, c.low, c.high); got != c.want {
			t.Errorf("deaths(%d, %d, %d) = %q, want %q", c.best, c.low, c.high, got, c.want)
		}
	}
}

func TestMonthsAndFileName(t *testing.T) {
	got := months(time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC))
	var names []string
	for _, m := range got {
		names = append(names, FileName(m.Year(), m.Month()))
	}
	if want := []string{"GEDEvent_v26_0_8.csv", "GEDEvent_v26_0_9.csv", "GEDEvent_v26_0_10.csv"}; !slices.Equal(names, want) {
		t.Fatalf("%v, want %v", names, want)
	}
	if n := FileName(2025, time.December); n != "GEDEvent_v25_0_12.csv" {
		t.Fatal(n)
	}
	jan := months(time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC))
	if jan[0].Month() != time.October || jan[len(jan)-1] != time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC) {
		t.Fatalf("across the year %v", jan)
	}
}

type fakeStore struct {
	batches  [][]domain.Event
	country  []domain.CountryDeaths
	sweptAt  time.Time
	expiries int
}

func (f *fakeStore) SaveCountryDeaths(_ context.Context, rows []domain.CountryDeaths) (int, error) {
	f.country = append(f.country, rows...)
	return len(rows), nil
}

func (f *fakeStore) Upsert(_ context.Context, sourceID string, events []domain.Event) (int, error) {
	if sourceID != ID {
		panic(sourceID)
	}
	f.batches = append(f.batches, events)
	return len(events), nil
}

func (*fakeStore) Delete(context.Context, string, []string) (int, error) { return 0, nil }

func (f *fakeStore) ResolveExpired(_ context.Context, _ string, now time.Time) (int, error) {
	f.sweptAt = now
	return f.expiries, nil
}

var _ Store = (*fakeStore)(nil)

func serve(t *testing.T, files map[string][]byte) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, ok := files[strings.TrimPrefix(r.URL.Path, "/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Last-Modified", "Tue, 20 Oct 2026 20:37:37 GMT")
		_, _ = w.Write(b)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestPoll(t *testing.T) {
	// October and November are not released yet (404).
	srv := serve(t, map[string][]byte{"GEDEvent_v26_0_9.csv": fixture(t)})

	// 2026-12-10: events that ended by 2026-09-10 (Mali, 639918, 645075)
	// are past their 90 days; Brazil (ended 2026-09-14) is not. The window
	// starts in September, so August is not read.
	now := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	store := &fakeStore{expiries: 2}
	s := &Source{base: srv.URL + "/", client: fetch.New(fetch.Options{HostGap: time.Millisecond}), store: store, now: func() time.Time { return now }}
	res, err := s.Poll(t.Context(), domain.Validators{})
	if err != nil {
		t.Fatal(err)
	}
	if !store.sweptAt.Equal(now) {
		t.Errorf("swept at %v", store.sweptAt)
	}
	var got []string
	for _, b := range store.batches {
		for _, e := range b {
			got = append(got, e.SourceEventID)
		}
	}
	if !slices.Equal(got, []string{"644306", "645393", "645598"}) {
		t.Fatalf("stored %v", got)
	}
	// Bangladesh's country-level row ended 2026-09-30: still inside.
	if len(store.country) != 1 || store.country[0].SourceEventID != "644962" {
		t.Errorf("country-level rows %+v", store.country)
	}
	if res.Upserted != 3+2 || !res.SourceUpdatedAt.Equal(time.Date(2026, 10, 20, 20, 37, 37, 0, time.UTC)) {
		t.Fatalf("result %+v", res)
	}
}

func TestPollLeavesOutExpiredCountryDeaths(t *testing.T) {
	srv := serve(t, map[string][]byte{"GEDEvent_v26_0_9.csv": fixture(t)})
	now := time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC) // 90 days after 2026-09-30
	store := &fakeStore{}
	s := &Source{base: srv.URL + "/", client: fetch.New(fetch.Options{HostGap: time.Millisecond}), store: store, now: func() time.Time { return now }}
	if _, err := s.Poll(t.Context(), domain.Validators{}); err != nil {
		t.Fatal(err)
	}
	if len(store.country) != 0 {
		t.Errorf("stored %+v", store.country)
	}
}

func TestPollNewerMonthWinsAndBatches(t *testing.T) {
	fixture := fixture(t)
	header, rows, _ := strings.Cut(string(fixture), "\r\n")
	mali, _, _ := strings.Cut(rows, "\r\n")
	// 450 copies of one row under new ids: three batches.
	var b strings.Builder
	b.WriteString(header + "\r\n")
	for i := range 450 {
		b.WriteString(strings.Replace(mali, "640181,", strconv.Itoa(900000+i)+",", 1) + "\r\n")
	}
	august := header + "\r\n" + strings.Replace(mali, "Check deaths", "Clear", 1) + "\r\n"
	srv := serve(t, map[string][]byte{"GEDEvent_v26_0_8.csv": []byte(august), "GEDEvent_v26_0_9.csv": fixture, "GEDEvent_v26_0_10.csv": []byte(b.String())})

	now := time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC)
	store := &fakeStore{}
	s := &Source{base: srv.URL + "/", client: fetch.New(fetch.Options{HostGap: time.Millisecond}), store: store, now: func() time.Time { return now }}
	if _, err := s.Poll(t.Context(), domain.Validators{}); err != nil {
		t.Fatal(err)
	}
	var sizes []int
	all := map[string]domain.Event{}
	for _, batch := range store.batches {
		sizes = append(sizes, len(batch))
		for _, e := range batch {
			all[e.SourceEventID] = e
		}
	}
	if !slices.Equal(sizes, []int{200, 200, 56}) {
		t.Errorf("batches %v", sizes)
	}
	if all["640181"].Attrs["codeStatus"] != "Check deaths" {
		t.Errorf("September's copy should win over August's: %v", all["640181"].Attrs["codeStatus"])
	}
}

func TestPollNoReleaseFails(t *testing.T) {
	srv := serve(t, nil)
	s := &Source{base: srv.URL + "/", client: fetch.New(fetch.Options{HostGap: time.Millisecond}), store: &fakeStore{}, now: time.Now}
	if _, err := s.Poll(t.Context(), domain.Validators{}); err == nil || !strings.Contains(err.Error(), "no monthly release") {
		t.Fatalf("err %v", err)
	}
}

func TestInfo(t *testing.T) {
	info := (&Source{}).Info()
	if info.ID != ID || info.License != "CC BY 4.0" || info.Attribution == "" || !info.Enabled || info.PollInterval != 6*time.Hour {
		t.Fatalf("%+v", info)
	}
}

// An outage must be retried for hours, not minutes, and the retries must
// end before the next poll starts a new job.
func TestPollRetriesFillTheInterval(t *testing.T) {
	var waited time.Duration
	for attempt := 1; attempt < New(nil, nil).PollAttempts(); attempt++ {
		n := time.Duration(attempt)
		waited += n * n * n * n * time.Second // River's default backoff
	}
	if waited < PollInterval/2 || waited > PollInterval {
		t.Errorf("retries span %s of a %s interval", waited, PollInterval)
	}
}
