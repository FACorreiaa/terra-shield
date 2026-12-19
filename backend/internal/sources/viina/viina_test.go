package viina

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"shield/internal/domain"
	"shield/internal/fetch"
)

// fakeRepo stands in for the database: every place has a 10 km² cell.
type fakeRepo struct {
	state    domain.FrontLineState
	ok       bool
	places   []domain.FrontLinePlace
	saved    *domain.FrontLine
	replaced int
}

func (f *fakeRepo) State(context.Context) (domain.FrontLineState, bool, error) {
	return f.state, f.ok, nil
}
func (f *fakeRepo) PlaceCount(context.Context) (int64, error) { return int64(len(f.places)), nil }
func (f *fakeRepo) ReplacePlaces(_ context.Context, p []domain.FrontLinePlace) error {
	f.places, f.replaced = p, f.replaced+1
	return nil
}

func (f *fakeRepo) Areas(_ context.Context, ids []int64) (map[int64]float64, error) {
	out := map[int64]float64{}
	for _, id := range ids {
		for _, p := range f.places {
			if p.ID == id {
				out[id] = 10
			}
		}
	}
	return out, nil
}

func (f *fakeRepo) Shapes(_ context.Context, ids []int64, _ float64) ([]byte, error) {
	return fmt.Appendf(nil, `{"type":"FeatureCollection","ids":%v}`, ids), nil
}

func (f *fakeRepo) Save(_ context.Context, fl *domain.FrontLine) error {
	f.saved, f.ok = fl, true
	f.state = fl.FrontLineState
	return nil
}

// viinaServer serves the repository's raw files and LFS objects.
type viinaServer struct {
	*httptest.Server
	zip      []byte
	tess     []byte
	mediaHit int
	pointer  string // override the pointer body
	noETag   bool   // serve the cells without an ETag
}

func newViina(t *testing.T, csv string) *viinaServer {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("control_latest_2026.csv")
	_, _ = w.Write([]byte(csv))
	_ = zw.Close()
	v := &viinaServer{zip: buf.Bytes(), tess: []byte(`{"type":"FeatureCollection","features":[
		{"properties":{"geonameid":1.0,"name":"One"},"geometry":{"type":"Polygon","coordinates":[]}},
		{"properties":{"geonameid":2.0,"name":"Two"},"geometry":{"type":"Polygon","coordinates":[]}}]}`)}
	v.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/raw/control_latest_2026.zip":
			if v.pointer != "" {
				_, _ = w.Write([]byte(v.pointer))
				return
			}
			sum := sha256.Sum256(v.zip)
			fmt.Fprintf(w, "version https://git-lfs.github.com/spec/v1\noid sha256:%s\nsize %d\n", hex.EncodeToString(sum[:]), len(v.zip))
		case "/media/control_latest_2026.zip":
			v.mediaHit++
			_, _ = w.Write(v.zip)
		case "/raw/gn_UA_tess.geojson":
			if v.noETag {
				_, _ = w.Write(v.tess)
				return
			}
			w.Header().Set("ETag", `"tess-1"`)
			if r.Header.Get("If-None-Match") == `"tess-1"` {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			_, _ = w.Write(v.tess)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(v.Close)
	return v
}

func source(v *viinaServer, repo *fakeRepo, now time.Time) *Source {
	s := New(fetch.New(fetch.Options{HostGap: time.Millisecond}), repo, true)
	s.raw, s.media = v.URL+"/raw/", v.URL+"/media/"
	s.now = func() time.Time { return now }
	return s
}

func controlCSV() string {
	var b strings.Builder
	b.WriteString(head)
	for d := 20261212; d <= 20261218; d++ {
		s := "UA"
		if d >= 20261216 {
			s = "RU"
		}
		b.WriteString(row("1", itoa(d), s, s))
		b.WriteString(row("2", itoa(d), "UA", "UA"))
		b.WriteString(row("3", itoa(d), "RU", "RU")) // no cell: left out
	}
	return b.String()
}

func TestPollLoadsOnceAndServesUntilARelease(t *testing.T) {
	v := newViina(t, controlCSV())
	repo := &fakeRepo{}
	now := time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)
	s := source(v, repo, now)

	res, err := s.Poll(context.Background(), domain.Validators{})
	if err != nil {
		t.Fatal(err)
	}
	if repo.replaced != 1 || repo.saved == nil || v.mediaHit != 1 || res.Upserted != 1 || !res.SourceUpdatedAt.Equal(time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("first poll: replaced %d media %d result %+v", repo.replaced, v.mediaHit, res)
	}
	var days []struct {
		Date      string  `json:"date"`
		ToRussia  []int64 `json:"toRussia"`
		ToUkraine []int64 `json:"toUkraine"`
		AreaKm2   struct{ ToRussia, ToUkraine float64 }
	}
	if err := json.Unmarshal(repo.saved.Days, &days); err != nil || len(days) != 6 {
		t.Fatalf("days %s %v", repo.saved.Days, err)
	}
	if d := days[3]; d.Date != "2026-12-16" || len(d.ToRussia) != 1 || d.ToRussia[0] != 1 || d.AreaKm2.ToRussia != 10 || d.ToUkraine == nil {
		t.Errorf("the change: %+v", d)
	}
	if string(repo.saved.Holds) != `{"1":"UUURRR"}` {
		t.Errorf("holds %s (place 3 has no cell, so it is not served)", repo.saved.Holds)
	}
	sum := sha256.Sum256(repo.saved.Shapes)
	if repo.saved.ShapesHash != hex.EncodeToString(sum[:]) || !strings.HasPrefix(repo.saved.ControlOID, "2026:") || repo.saved.PlacesETag != `"tess-1"` {
		t.Errorf("saved %+v", repo.saved.FrontLineState)
	}

	// Same release, same cells: nothing downloaded.
	res, err = s.Poll(context.Background(), domain.Validators{})
	if err != nil || !res.NotModified || v.mediaHit != 1 || repo.replaced != 1 {
		t.Fatalf("second poll: %+v %v media %d", res, err, v.mediaHit)
	}

	// A new release is read; the cells are not.
	newViinaZip(t, v, controlCSV()+row("2", "20261219", "RU", "RU"))
	if _, err := s.Poll(context.Background(), domain.Validators{}); err != nil || v.mediaHit != 2 || repo.replaced != 1 {
		t.Fatalf("new release: %v media %d replaced %d", err, v.mediaHit, repo.replaced)
	}
}

func newViinaZip(t *testing.T, v *viinaServer, csv string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("control_latest_2026.csv")
	_, _ = w.Write([]byte(csv))
	_ = zw.Close()
	v.zip = buf.Bytes()
}

func TestPollFailsWhenVIINAStopsPublishing(t *testing.T) {
	v := newViina(t, controlCSV())
	repo := &fakeRepo{}
	late := time.Date(2026, 12, 22, 1, 0, 0, 0, time.UTC) // newest day is the 18th
	s := source(v, repo, late)
	if _, err := s.Poll(context.Background(), domain.Validators{}); !errors.Is(err, errOld) || repo.saved == nil {
		t.Fatalf("a stale release is stored but fails the poll: %v", err)
	}
	if _, err := s.Poll(context.Background(), domain.Validators{}); !errors.Is(err, errOld) {
		t.Fatalf("and keeps failing while nothing new comes: %v", err)
	}
}

func TestPollRefusesAFileThatDoesNotMatchItsOID(t *testing.T) {
	v := newViina(t, controlCSV())
	v.pointer = "version https://git-lfs.github.com/spec/v1\noid sha256:" + strings.Repeat("0", 64) + "\nsize 1\n"
	repo := &fakeRepo{}
	s := source(v, repo, time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC))
	if _, err := s.Poll(context.Background(), domain.Validators{}); err == nil || repo.saved != nil {
		t.Fatalf("a mismatched download must not be stored: %v", err)
	}
}

// Without an ETag on the cells, their content is compared, so an unchanged
// release is still not downloaded again.
func TestPollWithoutAnETagDownloadsOnce(t *testing.T) {
	v := newViina(t, controlCSV())
	v.noETag = true
	repo := &fakeRepo{}
	s := source(v, repo, time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC))
	for range 3 {
		if _, err := s.Poll(context.Background(), domain.Validators{}); err != nil {
			t.Fatal(err)
		}
	}
	if v.mediaHit != 1 || repo.replaced != 1 || !strings.HasPrefix(repo.saved.PlacesETag, hashKey) {
		t.Fatalf("media %d replaced %d key %q", v.mediaHit, repo.replaced, repo.saved.PlacesETag)
	}
}

// A release that cannot be read is downloaded once, not on every retry.
func TestPollDoesNotDownloadABrokenReleaseAgain(t *testing.T) {
	v := newViina(t, "geonameid,date,status\n1,20261218,UA\n")
	repo := &fakeRepo{}
	s := source(v, repo, time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC))
	for range 3 {
		if _, err := s.Poll(context.Background(), domain.Validators{}); !errors.Is(err, errHeader) {
			t.Fatalf("want the header error, got %v", err)
		}
	}
	if v.mediaHit != 1 || repo.saved != nil {
		t.Fatalf("media %d", v.mediaHit)
	}
	newViinaZip(t, v, controlCSV()) // VIINA fixes it
	if _, err := s.Poll(context.Background(), domain.Validators{}); err != nil || v.mediaHit != 2 {
		t.Fatalf("a new release is read: %v media %d", err, v.mediaHit)
	}
}

func TestLFSOID(t *testing.T) {
	if _, err := lfsOID([]byte("<html>rate limited</html>")); err == nil {
		t.Error("not a pointer")
	}
	if _, err := lfsOID([]byte("version https://git-lfs.github.com/spec/v1\noid sha256:xyz\n")); err == nil {
		t.Error("bad oid")
	}
}
