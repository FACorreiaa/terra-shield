package domain

import (
	"encoding/json"
	"time"
)

// FrontLinePlace is one populated place's cell from VIINA's tessellation
// of Ukraine (ADR 43), keyed by its GeoNames id. Geometry is GeoJSON.
type FrontLinePlace struct {
	ID       int64
	Name     string
	Geometry json.RawMessage
}

// FrontLineState is what the worker needs to know whether a new VIINA
// release or tessellation has appeared since the last load.
type FrontLineState struct {
	ControlOID string // Git LFS oid(s) of the control file(s) read
	PlacesETag string
	Newest     time.Time // newest published day, UTC midnight
}

// FrontLine is the computed window (ADR 43). Days and Holds are the JSON
// the API serves; Shapes is the GeoJSON of every place they name.
type FrontLine struct {
	FrontLineState
	Version    string
	Days       json.RawMessage
	Holds      json.RawMessage
	Shapes     []byte // empty when read for the summary
	ShapesHash string
	UpdatedAt  time.Time
}
