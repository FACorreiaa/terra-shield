// Package antimeridian cuts polygons drawn in unwrapped longitude (a
// forecast cone from 159.9° to 190.7°) into parts that each lie within
// [-180, 180], so the store never reads them the long way round the world.
// Shared by the cyclone forecast sources (NHC, JMA).
package antimeridian

import "math"

// SignedArea is the shoelace sum of a closed ring: negative for a
// clockwise ring.
func SignedArea(ring [][2]float64) float64 {
	var a float64
	for i := 0; i+1 < len(ring); i++ {
		a += ring[i][0]*ring[i+1][1] - ring[i+1][0]*ring[i][1]
	}
	return a / 2
}

// Split cuts a polygon (outer ring first, then holes) into the parts that
// fall in each 360°-wide band of longitude, each shifted into [-180, 180].
// A polygon already within range is returned as is. Holes are cut the same
// way and kept with the part they fall in; the store repairs any sliver the
// cut leaves along the meridian.
func Split(poly [][][2]float64) [][][][2]float64 {
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, p := range poly[0] {
		lo, hi = math.Min(lo, p[0]), math.Max(hi, p[0])
	}
	if lo >= -180 && hi <= 180 {
		return [][][][2]float64{poly}
	}
	var out [][][][2]float64
	for shift := -720.0; shift <= 720; shift += 360 {
		left, right := -180+shift, 180+shift
		if hi <= left || lo >= right {
			continue
		}
		var part [][][2]float64
		for i, ring := range poly {
			r := clipX(clipX(ring, left, true), right, false)
			if len(r) < 4 || math.Abs(SignedArea(r)) < 1e-9 {
				if i == 0 {
					break // no outer ring on this side
				}
				continue
			}
			for j := range r {
				r[j][0] -= shift
			}
			part = append(part, r)
		}
		if len(part) > 0 {
			out = append(out, part)
		}
	}
	return out
}

// Wrap brings a longitude into [-180, 180].
func Wrap(x float64) float64 {
	for x > 180 {
		x -= 360
	}
	for x < -180 {
		x += 360
	}
	return x
}

// clipX keeps the part of a closed ring on one side of the meridian x
// (x and east when keepAbove, else x and west): Sutherland–Hodgman
// against one half-plane. The result is closed, or nil.
func clipX(ring [][2]float64, x float64, keepAbove bool) [][2]float64 {
	if len(ring) < 4 {
		return nil
	}
	inside := func(p [2]float64) bool {
		if keepAbove {
			return p[0] >= x
		}
		return p[0] <= x
	}
	cross := func(a, b [2]float64) [2]float64 {
		t := (x - a[0]) / (b[0] - a[0])
		return [2]float64{x, a[1] + t*(b[1]-a[1])}
	}
	pts := ring[:len(ring)-1] // drop the closing point
	var out [][2]float64
	for i, cur := range pts {
		prev := pts[(i+len(pts)-1)%len(pts)]
		switch {
		case inside(cur) && inside(prev):
			out = append(out, cur)
		case inside(cur):
			out = append(out, cross(prev, cur), cur)
		case inside(prev):
			out = append(out, cross(prev, cur))
		}
	}
	if len(out) < 3 {
		return nil
	}
	return append(out, out[0])
}
