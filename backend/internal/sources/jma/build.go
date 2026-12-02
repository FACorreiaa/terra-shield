package jma

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"shield/internal/domain"
	"shield/internal/severity"
)

// tenToOneMinute converts JMA's 10-minute mean wind to the 1-minute
// sustained wind NHC and GDACS rate on, for the severity level only
// (owner, 2026-12-02): the at-sea factor of the WMO-supported review of
// wind-averaging conversions (Harper, Kepert and Ginger; WMO/TD-No. 1555),
// 1-minute × 0.93 = 10-minute, in place of the traditional 0.88. Read
// through secondary copies, not WMO's own text. JMA's own figure is what
// is shown, always.
const tenToOneMinute = 0.93

// page is JMA's English typhoon map, the official page for every storm.
const page = "https://www.jma.go.jp/bosai/map.html#contents=typhoon&lang=en"

// build makes the storm's event from its latest report.
func build(r *report) (domain.Event, error) {
	if len(r.Fixes) == 0 {
		return domain.Event{}, fmt.Errorf("jma %s: no analysis", r.EventID)
	}
	now := r.Fixes[0]
	peak := now
	for i := 1; i < len(r.Fixes); i++ {
		if r.Fixes[i].WindKt > peak.WindKt {
			peak = r.Fixes[i]
		}
	}
	geom, err := cone(r.Fixes)
	if err != nil {
		return domain.Event{}, err
	}
	if geom == nil {
		geom, _ = json.Marshal(map[string]any{"type": "Point", "coordinates": []float64{now.Lon, now.Lat}})
	}

	attrs := map[string]any{
		"eventId":       r.EventID,
		"serial":        r.Serial,
		"issuedAt":      r.Issued.UTC().Format(time.RFC3339),
		"analysisAt":    now.At.Format(time.RFC3339),
		"position":      []float64{now.Lon, now.Lat},
		"class":         now.Class,
		"windAveraging": "10-minute",
		"forecast":      track(r.Fixes),
	}
	set := func(k string, v float64) {
		if v > 0 {
			attrs[k] = v
		}
	}
	set("windKt", now.WindKt)
	set("gustKt", now.GustKt)
	set("pressureMb", now.Pressure) // hPa and mb are the same unit
	set("peakWindKt", peak.WindKt)
	set("movementKt", now.SpeedKt)
	for k, v := range map[string]string{
		"name": r.Name, "number": r.Number, "remark": r.Remark,
		"intensityClass": now.Intensity, "sizeClass": now.Size, "location": now.Location,
		"movementDir": compass[now.Direction],
	} {
		if v != "" {
			attrs[k] = v
		}
	}
	if v := radiusAttr(now.Storm); v != nil {
		attrs["stormRadiusKm"] = v
	}
	if v := radiusAttr(now.Gale); v != nil {
		attrs["galeRadiusKm"] = v
	}

	return domain.Event{
		SourceEventID:  r.EventID,
		Type:           domain.TypeTropicalCyclone,
		Kind:           domain.KindForecast,
		Status:         domain.StatusActive,
		Severity:       severity.CycloneWindKt(peak.WindKt / tenToOneMinute).String(),
		SourceSeverity: sourceSeverity(now, peak),
		Title:          title(r),
		Summary:        summary(now, peak),
		Geometry:       geom,
		Position:       &[2]float64{now.Lon, now.Lat},
		ObservedAt:     now.At,
		UpdatedAt:      r.Issued.UTC(),
		URL:            page,
		Attrs:          attrs,
	}, nil
}

// track is the analysis and forecasts for attrs, in NHC's shape, plus
// JMA's circles verbatim.
func track(fixes []fix) []map[string]any {
	out := make([]map[string]any, 0, len(fixes))
	for i := range fixes {
		f := &fixes[i]
		m := map[string]any{"tau": f.Tau, "at": f.At.Format(time.RFC3339), "lon": f.Lon, "lat": f.Lat}
		if f.WindKt > 0 {
			m["windKt"] = f.WindKt
		}
		if f.GustKt > 0 {
			m["gustKt"] = f.GustKt
		}
		if f.Pressure > 0 {
			m["pressureMb"] = f.Pressure
		}
		if f.Class != "" {
			m["stormType"] = f.Class
		}
		if f.Estimate {
			m["estimate"] = true
		}
		if v := radiusAttr(f.Circle); v != nil {
			m["radiusKm"] = v
		}
		if f.Tau > 0 {
			if v := radiusAttr(f.Storm); v != nil {
				m["stormWarningKm"] = v
			}
		}
		out = append(out, m)
	}
	return out
}

// radiusAttr is a circle's radius: a number for a whole circle, else each
// direction's radius; nil for none.
func radiusAttr(axes []axis) any {
	switch {
	case len(axes) == 0:
		return nil
	case len(axes) == 1 && axes[0].Direction == "":
		return axes[0].Km
	}
	out := make([]map[string]any, 0, len(axes))
	for _, a := range axes {
		dir := compass[a.Direction]
		if dir == "" {
			dir = a.Direction
		}
		out = append(out, map[string]any{"direction": dir, "km": a.Km})
	}
	return out
}

// compass is JMA's 16-point kanji in English.
var compass = map[string]string{
	"北": "N", "北北東": "NNE", "北東": "NE", "東北東": "ENE",
	"東": "E", "東南東": "ESE", "南東": "SE", "南南東": "SSE",
	"南": "S", "南南西": "SSW", "南西": "SW", "西南西": "WSW",
	"西": "W", "西北西": "WNW", "北西": "NW", "北北西": "NNW",
}

var classNames = map[string]string{
	"TY": "typhoon", "STS": "severe tropical storm", "TS": "tropical storm",
	"TD": "tropical depression", "LOW": "extratropical low",
	"Hurricane": "hurricane", "Tropical Storm": "tropical storm",
}

var intensityNames = map[string]string{"強い": "strong", "非常に強い": "very strong", "猛烈な": "violent"}

// label is JMA's class in English: "very strong typhoon".
func label(f fix) string {
	name := classNames[f.Class]
	if name == "" {
		name = "tropical cyclone"
	}
	if i := intensityNames[f.Intensity]; i != "" {
		return i + " " + name
	}
	return name
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// title is "Typhoon Talim (1718)"; a depression has no name yet.
func title(r *report) string {
	now := r.Fixes[0]
	if r.Name != "" {
		name := strings.ToUpper(r.Name[:1]) + strings.ToLower(r.Name[1:])
		t := capitalize(classNames[now.Class])
		if t == "" {
			t = "Tropical cyclone"
		}
		t += " " + name
		if r.Number != "" {
			t += " (" + r.Number + ")"
		}
		return t
	}
	if now.Class == "TD" {
		for i := 1; i < len(r.Fixes); i++ {
			if c := r.Fixes[i].Class; c == "TS" || c == "STS" || c == "TY" {
				return "Tropical depression, forecast to become a tropical storm"
			}
		}
		return "Tropical depression"
	}
	return capitalize(label(now))
}

// sourceSeverity is JMA's class now and, when stronger, at its forecast
// peak: "Strong typhoon now, very strong typhoon forecast".
func sourceSeverity(now, peak fix) string {
	s := capitalize(label(now))
	if peak.WindKt > now.WindKt && label(peak) != label(now) {
		s += " now, " + label(peak) + " forecast"
	}
	return s
}

func kmh(kt float64) float64 { return math.Round(kt * 1.852) }

func summary(now, peak fix) string {
	var parts []string
	if now.WindKt > 0 {
		parts = append(parts, fmt.Sprintf("Maximum sustained winds %.0f kt (%.0f km/h), 10-minute mean", now.WindKt, kmh(now.WindKt)))
	}
	if now.GustKt > 0 {
		parts = append(parts, fmt.Sprintf("gusts %.0f kt", now.GustKt))
	}
	if now.Pressure > 0 {
		parts = append(parts, fmt.Sprintf("central pressure %.0f hPa", now.Pressure))
	}
	if dir := compass[now.Direction]; dir != "" && now.SpeedKt > 0 {
		parts = append(parts, fmt.Sprintf("moving %s at %.0f kt", dir, now.SpeedKt))
	}
	s := strings.Join(parts, "; ")
	if peak.WindKt > now.WindKt {
		if s != "" {
			s += ". "
		}
		s += fmt.Sprintf("Forecast to peak at %.0f kt (%.0f km/h)", peak.WindKt, kmh(peak.WindKt))
	}
	if s != "" {
		s += ". "
	}
	return s + "Forecast by the Japan Meteorological Agency."
}
