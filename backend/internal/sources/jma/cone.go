package jma

import (
	"encoding/json"
	"errors"
	"math"
	"sort"

	"shield/internal/geo/antimeridian"
)

const (
	earthKm      = 6371.0088 // mean radius
	circlePoints = 64
)

// cone draws JMA's forecast as its chart does: each 70% forecast circle,
// joined to the next by their tangents. The analysis position counts as a
// circle of radius 0; estimated positions (推定, one hour on, no circle) do
// not shape it. Each consecutive pair becomes the convex hull of the
// two circles; the cone is the MultiPolygon of those hulls, overlapping,
// and the store's structure repair unions them into one area (ADR 37).
// Hulls are built in unwrapped longitude and cut at the antimeridian.
// A report with no forecast circle draws nil.
func cone(all []fix) (json.RawMessage, error) {
	var fixes []fix
	for i := range all {
		if i == 0 || (!all[i].Estimate && len(all[i].Circle) > 0) {
			fixes = append(fixes, all[i])
		}
	}
	if len(fixes) < 2 {
		return nil, nil
	}
	// Unwrap: each center within 180° of the one before it.
	lons := make([]float64, len(fixes))
	lons[0] = fixes[0].Lon
	for i := 1; i < len(fixes); i++ {
		d := math.Mod(fixes[i].Lon-lons[i-1]+540, 360) - 180
		lons[i] = lons[i-1] + d
	}
	rings := make([][][2]float64, len(fixes))
	for i := range fixes {
		r := 0.0
		if i > 0 {
			r = maxKm(fixes[i].Circle)
		}
		rings[i] = circle(lons[i], fixes[i].Lat, r)
	}
	var out [][][][2]float64
	for i := 0; i+1 < len(rings); i++ {
		hull := convexHull(append(append([][2]float64{}, rings[i]...), rings[i+1]...))
		if len(hull) < 4 {
			continue
		}
		out = append(out, antimeridian.Split([][][2]float64{hull})...)
	}
	if len(out) == 0 {
		return nil, errors.New("jma cone: empty")
	}
	return json.Marshal(map[string]any{"type": "MultiPolygon", "coordinates": round(out)})
}

// circle is the geodesic circle of radius km around (lon, lat), as points
// (not closed); a single point for radius 0. Longitudes stay near lon,
// unwrapped.
func circle(lon, lat, km float64) [][2]float64 {
	if km <= 0 {
		return [][2]float64{{lon, lat}}
	}
	φ1, λ1 := lat*math.Pi/180, lon*math.Pi/180
	δ := km / earthKm
	out := make([][2]float64, 0, circlePoints)
	for k := range circlePoints {
		θ := 2 * math.Pi * float64(k) / circlePoints
		φ2 := math.Asin(math.Sin(φ1)*math.Cos(δ) + math.Cos(φ1)*math.Sin(δ)*math.Cos(θ))
		λ2 := λ1 + math.Atan2(math.Sin(θ)*math.Sin(δ)*math.Cos(φ1), math.Cos(δ)-math.Sin(φ1)*math.Sin(φ2))
		out = append(out, [2]float64{λ2 * 180 / math.Pi, φ2 * 180 / math.Pi})
	}
	return out
}

// convexHull is Andrew's monotone chain: a closed counter-clockwise ring
// (the GeoJSON outer winding).
func convexHull(pts [][2]float64) [][2]float64 {
	sort.Slice(pts, func(i, j int) bool {
		if pts[i][0] != pts[j][0] {
			return pts[i][0] < pts[j][0]
		}
		return pts[i][1] < pts[j][1]
	})
	cross := func(o, a, b [2]float64) float64 {
		return (a[0]-o[0])*(b[1]-o[1]) - (a[1]-o[1])*(b[0]-o[0])
	}
	var lower, upper [][2]float64
	for _, p := range pts {
		for len(lower) >= 2 && cross(lower[len(lower)-2], lower[len(lower)-1], p) <= 0 {
			lower = lower[:len(lower)-1]
		}
		lower = append(lower, p)
	}
	for i := len(pts) - 1; i >= 0; i-- {
		p := pts[i]
		for len(upper) >= 2 && cross(upper[len(upper)-2], upper[len(upper)-1], p) <= 0 {
			upper = upper[:len(upper)-1]
		}
		upper = append(upper, p)
	}
	hull := make([][2]float64, 0, len(lower)+len(upper))
	hull = append(hull, lower[:len(lower)-1]...)
	hull = append(hull, upper[:len(upper)-1]...)
	if len(hull) < 3 {
		return nil
	}
	return append(hull, hull[0])
}

// round keeps 4 decimals (about 11 m), so an unchanged forecast always
// serializes to the same bytes.
func round(polys [][][][2]float64) [][][][2]float64 {
	for _, poly := range polys {
		for _, ring := range poly {
			for i := range ring {
				ring[i][0] = math.Round(ring[i][0]*1e4) / 1e4
				ring[i][1] = math.Round(ring[i][1]*1e4) / 1e4
			}
		}
	}
	return polys
}
