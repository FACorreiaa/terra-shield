// Package frontline serves front line changes in Ukraine (ADR 43): GET
// /v1/front-line and the cells' shapes. Computed daily by the worker from
// VIINA, where DeepStateMap and UAControlMap agree.
package frontline

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"

	"shield/internal/domain"
	"shield/internal/httpx"
	"shield/internal/server"

	"github.com/labstack/echo/v5"
)

// Repository reads the layer. store.FrontLineRepository is one.
type Repository interface {
	Latest(ctx context.Context) (*domain.FrontLine, bool, error)
	ShapesByHash(ctx context.Context, hash string) ([]byte, bool, error)
}

const (
	// maxAge: VIINA publishes about once a day.
	maxAge = time.Hour
)

// Feature mounts /v1/front-line.
type Feature struct {
	repo Repository // nil when no database is configured (routes command)
	on   bool
}

// New builds the feature. With on false (production until VIINA confirms
// the license) both routes answer 404.
func New(r Repository, on bool) *Feature { return &Feature{repo: r, on: on} }

// Name implements server.Feature.
func (*Feature) Name() string { return "frontline" }

// Register implements server.Feature.
func (f *Feature) Register(r *server.Routes) error {
	r.V1.GET("/front-line", f.get)
	r.V1.GET("/front-line/shapes/:file", f.shapes)
	return nil
}

// Attribution is what the layer must show (ODbL 1.0 and VIINA's own
// citation), and what it is built from.
type Attribution struct {
	Notice      string `json:"notice"`
	LicenseURL  string `json:"licenseUrl"`
	Citation    string `json:"citation"`
	SourceURL   string `json:"sourceUrl"`
	Uses        string `json:"uses"`
	NamesCredit string `json:"namesCredit"`
}

var attribution = Attribution{ //nolint:gosec // a license notice, not a credential
	Notice:      "Contains information from VIINA, which is made available here under the Open Database License (ODbL).",
	LicenseURL:  "https://opendatacommons.org/licenses/odbl/1-0/",
	Citation:    "Zhukov, Yuri and Natalie Ayers (2023). VIINA 2.0: Violent Incident Information from News Articles on the 2022 Russian Invasion of Ukraine. Washington, DC: Georgetown University.",
	SourceURL:   "https://github.com/zhukovyuri/VIINA",
	Uses:        "Built from DeepStateMap and UAControlMap",
	NamesCredit: "Place names: GeoNames (CC BY 4.0)",
}

const basis = "A place changed hands when both DeepStateMap and UAControlMap, as coded by VIINA, moved it."

type response struct {
	Version     string          `json:"version"`
	NewestDate  string          `json:"newestDate"`
	UpdatedAt   time.Time       `json:"updatedAt"`
	Basis       string          `json:"basis"`
	Attribution Attribution     `json:"attribution"`
	Shapes      string          `json:"shapes"`
	Days        json.RawMessage `json:"days"`
	Holds       json.RawMessage `json:"holds"`
}

func (f *Feature) get(c *echo.Context) error {
	if !f.on {
		return unavailable("the front line layer is off")
	}
	if f.repo == nil {
		return httpx.Abort(http.StatusServiceUnavailable, "database not configured")
	}
	fl, ok, err := f.repo.Latest(c.Request().Context())
	if err != nil {
		return err
	}
	if !ok {
		return unavailable("the front line has not loaded yet")
	}
	body, err := json.Marshal(response{
		Version: fl.Version, NewestDate: fl.Newest.Format(time.DateOnly), UpdatedAt: fl.UpdatedAt,
		Basis: basis, Attribution: attribution,
		Shapes: "/v1/front-line/shapes/" + fl.ShapesHash + ".geojson",
		Days:   fl.Days, Holds: fl.Holds,
	})
	if err != nil {
		return err
	}
	return httpx.Cached(c, echo.MIMEApplicationJSON, body, httpx.ETag(body), maxAge)
}

// unavailable is a 404 a client reads as "not yet", not as a bad URL.
func unavailable(reason string) *httpx.Error {
	e := httpx.NotFound(reason)
	e.Code = "front_line_unavailable"
	return e
}

var shapesFile = regexp.MustCompile(`^[0-9a-f]{64}\.geojson$`)

func (f *Feature) shapes(c *echo.Context) error {
	if !f.on {
		return unavailable("the front line layer is off")
	}
	if f.repo == nil {
		return httpx.Abort(http.StatusServiceUnavailable, "database not configured")
	}
	file := c.Param("file")
	if !shapesFile.MatchString(file) {
		return httpx.NotFound("no such shapes file")
	}
	hash := strings.TrimSuffix(file, ".geojson")
	body, ok, err := f.repo.ShapesByHash(c.Request().Context(), hash)
	if err != nil {
		return err
	}
	if !ok {
		return httpx.NotFound("no such shapes file")
	}
	return httpx.Immutable(c, "application/geo+json", body, `"`+hash+`"`)
}
