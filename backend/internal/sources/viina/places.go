package viina

import (
	"encoding/json"
	"fmt"
	"math"

	"shield/internal/domain"
)

type tessFile struct {
	Type     string `json:"type"`
	Features []struct {
		Properties struct {
			GeonameID json.Number `json:"geonameid"`
			Name      string      `json:"name"`
		} `json:"properties"`
		Geometry json.RawMessage `json:"geometry"`
	} `json:"features"`
}

// ParsePlaces reads VIINA's tessellation of Ukraine (gn_UA_tess.geojson):
// one cell per populated place, the area the place stands for. The
// geometry is passed to PostGIS as it is. Its ids are written as floats
// ("461727.0"); they are whole numbers, and anything else is refused.
func ParsePlaces(body []byte) ([]domain.FrontLinePlace, error) {
	var f tessFile
	if err := json.Unmarshal(body, &f); err != nil {
		return nil, fmt.Errorf("viina: parse places: %w", err)
	}
	if f.Type != "FeatureCollection" || len(f.Features) == 0 {
		return nil, fmt.Errorf("viina: places file is not a FeatureCollection with features")
	}
	out := make([]domain.FrontLinePlace, 0, len(f.Features))
	seen := make(map[int64]bool, len(f.Features))
	for i := range f.Features {
		ft := &f.Features[i]
		v, err := ft.Properties.GeonameID.Float64()
		if err != nil || v != math.Trunc(v) || v <= 0 || v > 1<<53 {
			return nil, fmt.Errorf("viina: place %d: bad geonameid %q", i, ft.Properties.GeonameID)
		}
		id := int64(v)
		if seen[id] {
			continue
		}
		seen[id] = true
		if len(ft.Geometry) == 0 || string(ft.Geometry) == "null" {
			continue
		}
		out = append(out, domain.FrontLinePlace{ID: id, Name: ft.Properties.Name, Geometry: ft.Geometry})
	}
	return out, nil
}
