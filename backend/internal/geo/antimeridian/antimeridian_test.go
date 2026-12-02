package antimeridian

import (
	"slices"
	"testing"
)

func TestSplit(t *testing.T) {
	// 170°E to 190°E (170°W), clockwise.
	ring := [][2]float64{{170, 10}, {170, 20}, {190, 20}, {190, 10}, {170, 10}}
	parts := Split([][][2]float64{ring})
	if len(parts) != 2 {
		t.Fatalf("%d parts", len(parts))
	}
	for _, p := range parts {
		if a := SignedArea(p[0]); a > -99.9 || a < -100.1 {
			t.Fatalf("part %v area %v, want 10° x 10° clockwise", p[0], a)
		}
		for _, q := range p[0] {
			if q[0] < -180 || q[0] > 180 {
				t.Fatalf("part %v out of range", p[0])
			}
		}
	}
	within := [][2]float64{{10, 10}, {10, 20}, {20, 20}, {20, 10}, {10, 10}}
	if parts := Split([][][2]float64{within}); len(parts) != 1 || !slices.Equal(parts[0][0], within) {
		t.Fatalf("a polygon within range changed: %v", parts)
	}
}

func TestWrap(t *testing.T) {
	for in, want := range map[float64]float64{-192.7: 167.3, 198.4: -161.6, 180: 180, -180: -180, 45: 45} {
		if got := Wrap(in); got < want-1e-9 || got > want+1e-9 {
			t.Errorf("Wrap(%v) = %v, want %v", in, got, want)
		}
	}
}
