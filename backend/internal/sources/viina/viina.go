// Package viina loads front line changes in Ukraine (ADR 43) from VIINA
// 2.0 (Zhukov and Ayers), which codes the control of every populated place
// in Ukraine each day from several maps. Shield uses DeepStateMap's and
// UAControlMap's columns only (option A, owner 2026-12-19). ODbL 1.0.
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
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"shield/internal/domain"
	"shield/internal/fetch"
	"shield/internal/ingest"
)

const (
	// ID is the source key.
	ID = "viina"
	// PollInterval: the poll reads two small files (a 133-byte Git LFS
	// pointer and the tessellation's ETag) and downloads only when VIINA
	// publishes, about once a day. Hourly keeps "stale" close to the data's
	// own age (see MaxAge).
	PollInterval = time.Hour
	// MaxAge is how old VIINA's newest day may be before a poll fails, so
	// /v1/sources reports the layer stale. An unchanged file is otherwise
	// a successful poll.
	MaxAge = 3 * 24 * time.Hour
	// lookback is how far back readings are kept: the window plus room to
	// find when the two maps last agreed on a place.
	lookback = 40 * 24 * time.Hour
	// Tolerance simplifies the cells for the map, in degrees (about 50 m).
	Tolerance    = 0.0005
	pollAttempts = 4
)

// Repository is where the layer lives. store.FrontLineRepository is one.
type Repository interface {
	State(ctx context.Context) (domain.FrontLineState, bool, error)
	PlaceCount(ctx context.Context) (int64, error)
	ReplacePlaces(ctx context.Context, places []domain.FrontLinePlace) error
	Areas(ctx context.Context, ids []int64) (map[int64]float64, error)
	Shapes(ctx context.Context, ids []int64, tolerance float64) ([]byte, error)
	Save(ctx context.Context, f *domain.FrontLine) error
}

// Source polls VIINA's GitHub repository.
type Source struct {
	client  *fetch.Client
	store   Repository
	enabled bool
	raw     string // base of the repository's files (Git LFS pointers)
	media   string // base of the LFS objects
	now     func() time.Time

	mu        sync.Mutex
	failedKey string // the release and cells whose content failed to read
	failedErr error
}

// New builds the source. enabled is false unless FRONT_LINE_ENABLED is set:
// in production until VIINA confirms the license, and everywhere else so a
// development worker does not spend VIINA's LFS bandwidth (ADR 43).
func New(c *fetch.Client, r Repository, enabled bool) *Source {
	return &Source{
		client: c, store: r, enabled: enabled,
		raw:   "https://raw.githubusercontent.com/zhukovyuri/VIINA/main/Data/",
		media: "https://media.githubusercontent.com/media/zhukovyuri/VIINA/main/Data/",
		now:   time.Now,
	}
}

// Attribution is VIINA's required citation, and what it is built from.
const Attribution = "Zhukov, Yuri and Natalie Ayers (2023). VIINA 2.0: Violent Incident Information from News Articles on the 2022 Russian Invasion of Ukraine; built from DeepStateMap and UAControlMap"

// Info implements ingest.Source.
func (s *Source) Info() domain.SourceInfo {
	return domain.SourceInfo{
		ID:           ID,
		Name:         "VIINA front line changes",
		URL:          "https://github.com/zhukovyuri/VIINA",
		License:      "ODbL 1.0",
		Attribution:  Attribution,
		PollInterval: PollInterval,
		Enabled:      s.enabled,
		NonHazard:    true,
		Coverage:     []string{"UA"},
		Scope:        "Places in Ukraine that changed hands, where DeepStateMap and UAControlMap agree; about a day behind",
		TermsURL:     "https://opendatacommons.org/licenses/odbl/1-0/",
		Cadence:      "daily",
	}
}

// PollTimeout implements ingest.SlowSource: a release is a 36 MB download
// that unpacks to over 800 MB of CSV, read in about ten seconds.
func (*Source) PollTimeout() time.Duration { return 10 * time.Minute }

// PollAttempts implements ingest.PatientSource.
func (*Source) PollAttempts() int { return pollAttempts }

var (
	_ ingest.SlowSource    = (*Source)(nil)
	_ ingest.PatientSource = (*Source)(nil)
)

// controlFile names a year's control file (GeoNames places).
func controlFile(year int) string { return fmt.Sprintf("control_latest_%d.zip", year) }

const placesFile = "gn_UA_tess.geojson"

// release is one year's control file as the repository names it.
type release struct {
	year int
	oid  string // sha256 of the zip
	body []byte // the zip itself when the repository stopped using LFS
}

// Poll implements ingest.Source.
func (s *Source) Poll(ctx context.Context, _ domain.Validators) (ingest.Result, error) {
	now := s.now().UTC()
	from := now.Add(-lookback)

	held, ok, err := s.store.State(ctx)
	if err != nil {
		return ingest.Result{}, err
	}
	var rels []release
	for y := from.Year(); y <= now.Year(); y++ {
		r, found, err := s.pointer(ctx, y)
		if err != nil {
			return ingest.Result{}, err
		}
		if found {
			rels = append(rels, r)
		}
	}
	if len(rels) == 0 {
		return ingest.Result{}, fmt.Errorf("viina: no control file for %d or %d", from.Year(), now.Year())
	}
	key := oidKey(rels)

	count, err := s.store.PlaceCount(ctx)
	if err != nil {
		return ingest.Result{}, err
	}
	var sent domain.Validators
	if ok && count > 0 && !strings.HasPrefix(held.PlacesETag, hashKey) {
		sent.ETag = held.PlacesETag
	}
	places, err := s.client.Get(ctx, s.raw+placesFile, sent)
	if err != nil {
		return ingest.Result{}, err
	}
	placesKey := held.PlacesETag
	if !places.NotModified {
		placesKey = places.Validators.ETag
		if placesKey == "" { // no ETag: compare the content instead
			sum := sha256.Sum256(places.Body)
			placesKey = hashKey + hex.EncodeToString(sum[:])
		}
	}
	placesSame := ok && count > 0 && placesKey == held.PlacesETag

	if placesSame && key == held.ControlOID {
		return ingest.Result{NotModified: true, SourceUpdatedAt: held.Newest}, fresh(held.Newest, now)
	}
	// A release that failed to read is not downloaded again until VIINA
	// publishes another: a retry would only spend VIINA's LFS bandwidth.
	attempt := key + " " + placesKey
	if err := s.failedBefore(attempt); err != nil {
		return ingest.Result{}, err
	}

	if !placesSame {
		cells, err := ParsePlaces(places.Body)
		if err != nil {
			return ingest.Result{}, s.fail(attempt, err)
		}
		if err := s.store.ReplacePlaces(ctx, cells); err != nil {
			return ingest.Result{}, err
		}
	}

	t := &Table{}
	fromKey := from.Year()*10000 + int(from.Month())*100 + from.Day()
	for _, r := range rels {
		if err := s.read(ctx, r, fromKey, t); err != nil {
			var se *fetch.StatusError
			if errors.As(err, &se) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return ingest.Result{}, err // the network, not the content: retry
			}
			return ingest.Result{}, s.fail(attempt, err)
		}
	}
	c, err := Compute(t)
	if err != nil {
		return ingest.Result{}, s.fail(attempt, err)
	}
	f, err := s.build(ctx, c)
	if err != nil {
		return ingest.Result{}, err
	}
	f.ControlOID, f.PlacesETag, f.UpdatedAt = key, placesKey, now
	if err := s.store.Save(ctx, f); err != nil {
		return ingest.Result{}, err
	}
	return ingest.Result{Upserted: len(c.Places()), SourceUpdatedAt: c.Newest}, fresh(c.Newest, now)
}

// hashKey marks a stored places key that is the content's SHA-256, for a
// server that sends no ETag.
const hashKey = "sha256:"

// fail remembers that attempt's content could not be read.
func (s *Source) fail(attempt string, err error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failedKey, s.failedErr = attempt, err
	return err
}

// failedBefore is the error attempt's content gave last time, if any.
func (s *Source) failedBefore(attempt string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failedKey == attempt {
		return fmt.Errorf("%w (not downloaded again until VIINA publishes a new release)", s.failedErr)
	}
	return nil
}

var errOld = errors.New("viina: no new day published")

// fresh fails a poll whose newest day is older than MaxAge, so the source
// reads stale while the stored window keeps being served.
func fresh(newest, now time.Time) error {
	if now.Sub(newest) > MaxAge {
		return fmt.Errorf("%w since %s", errOld, newest.Format(time.DateOnly))
	}
	return nil
}

func oidKey(rels []release) string {
	parts := make([]string, len(rels))
	for i, r := range rels {
		parts[i] = strconv.Itoa(r.year) + ":" + r.oid
	}
	return strings.Join(parts, ",")
}

// pointer reads a year's control file entry. The repository keeps the
// files in Git LFS, so the raw URL serves a small pointer naming the
// object's sha256; found is false when the year has no file yet.
func (s *Source) pointer(ctx context.Context, year int) (release, bool, error) {
	resp, err := s.client.Get(ctx, s.raw+controlFile(year), domain.Validators{})
	var se *fetch.StatusError
	if errors.As(err, &se) && se.Status == http.StatusNotFound {
		return release{}, false, nil
	}
	if err != nil {
		return release{}, false, err
	}
	if bytes.HasPrefix(resp.Body, []byte("PK")) { // the zip itself, not a pointer
		sum := sha256.Sum256(resp.Body)
		return release{year: year, oid: hex.EncodeToString(sum[:]), body: resp.Body}, true, nil
	}
	oid, err := lfsOID(resp.Body)
	if err != nil {
		return release{}, false, fmt.Errorf("viina: %s: %w", controlFile(year), err)
	}
	return release{year: year, oid: oid}, true, nil
}

// lfsOID reads the sha256 from a Git LFS pointer file.
func lfsOID(pointer []byte) (string, error) {
	if !bytes.HasPrefix(pointer, []byte("version https://git-lfs.github.com/spec/v1")) {
		return "", errors.New("neither a zip nor a Git LFS pointer")
	}
	for _, line := range strings.Split(string(pointer), "\n") {
		if oid, ok := strings.CutPrefix(line, "oid sha256:"); ok {
			if _, err := hex.DecodeString(oid); err != nil || len(oid) != 64 {
				return "", fmt.Errorf("bad oid %q", oid)
			}
			return oid, nil
		}
	}
	return "", errors.New("Git LFS pointer without an oid")
}

// read downloads a release, checks it against its oid, and parses its CSV.
func (s *Source) read(ctx context.Context, r release, from int, t *Table) error {
	body := r.body
	if body == nil {
		resp, err := s.client.Get(ctx, s.media+controlFile(r.year), domain.Validators{})
		if err != nil {
			return err
		}
		body = resp.Body
	}
	if sum := sha256.Sum256(body); hex.EncodeToString(sum[:]) != r.oid {
		return fmt.Errorf("viina: %s does not match its oid", controlFile(r.year))
	}
	zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		return fmt.Errorf("viina: %s: %w", controlFile(r.year), err)
	}
	var csv *zip.File
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, ".csv") && !strings.Contains(f.Name, "__MACOSX") {
			if csv != nil {
				return fmt.Errorf("viina: %s holds more than one CSV", controlFile(r.year))
			}
			csv = f
		}
	}
	if csv == nil {
		return fmt.Errorf("viina: %s holds no CSV", controlFile(r.year))
	}
	rc, err := csv.Open()
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	return ParseControl(io.LimitReader(rc, 4<<30), from, t)
}

// Wire shapes of the stored window (ADR 43).
type (
	dayJSON struct {
		Date      string  `json:"date"`
		ToRussia  []int64 `json:"toRussia"`
		ToUkraine []int64 `json:"toUkraine"`
		AreaKm2   areaKm2 `json:"areaKm2"`
	}
	areaKm2 struct {
		ToRussia  float64 `json:"toRussia"`
		ToUkraine float64 `json:"toUkraine"`
	}
)

// build turns the changes into what the API serves: each day with the
// geodesic area that changed hands, the holds, and the cells' shapes.
func (s *Source) build(ctx context.Context, c *Changes) (*domain.FrontLine, error) {
	areas, err := s.store.Areas(ctx, c.Places())
	if err != nil {
		return nil, err
	}
	// A place VIINA codes but has no cell for cannot be drawn: it is left
	// out everywhere, so every id served has a shape.
	c.keep(func(id int64) bool { _, ok := areas[id]; return ok })
	ids := c.Places()
	sum := func(ids []int64) float64 {
		var a float64
		for _, id := range ids {
			a += areas[id]
		}
		return a
	}
	days := make([]dayJSON, len(c.Days))
	for i, d := range c.Days {
		days[i] = dayJSON{
			Date:      d.Date.Format(time.DateOnly),
			ToRussia:  nonNil(d.ToRussia),
			ToUkraine: nonNil(d.ToUkraine),
			AreaKm2:   areaKm2{ToRussia: sum(d.ToRussia), ToUkraine: sum(d.ToUkraine)},
		}
	}
	daysJSON, err := json.Marshal(days)
	if err != nil {
		return nil, err
	}
	holdsJSON, err := json.Marshal(c.Holds) // keys are written as strings, sorted
	if err != nil {
		return nil, err
	}
	shapes, err := s.store.Shapes(ctx, ids, Tolerance)
	if err != nil {
		return nil, err
	}
	hash := sha256.Sum256(shapes)
	return &domain.FrontLine{
		FrontLineState: domain.FrontLineState{Newest: c.Newest},
		Version:        c.Version,
		Days:           daysJSON,
		Holds:          holdsJSON,
		Shapes:         shapes,
		ShapesHash:     hex.EncodeToString(hash[:]),
	}, nil
}

func nonNil(s []int64) []int64 {
	if s == nil {
		return []int64{}
	}
	return s
}
