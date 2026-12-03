package tools

import (
	"context"
	"encoding/json"
	"math"
	"net/url"
	"slices"
	"strings"

	"github.com/google/uuid"

	"shield/internal/agent/llm"
	"shield/internal/features/params"
)

// Layers the layer_set tool names; the client lists the ones it has as
// "layer.set:<layer>" capabilities.
var layers = []string{"detections", "conflicts", "flights", "bases", "historic"}

var windows = []string{"1h", "6h", "24h", "7d"}

// maxHighlight bounds events_highlight.
const maxHighlight = 50

// ActionTools returns the client-action tools, in their fixed order (ADR
// 39, docs/agent.md "Client actions"). Each sends an action to the client
// and answers the model "done"; an action the client did not list in its
// capabilities is answered "not available in this app" and nothing is
// sent.
func ActionTools() []Tool {
	return []Tool{
		{
			Name:        "map_fit",
			Description: "Frame the user's map on an area. Prefer this to map_fly_to when showing a region, a country or a set of events.",
			Kind:        KindAction,
			Input:       llm.Object(llm.Field("bbox", bboxSchema)),
			Run: func(_ context.Context, t *Turn, input json.RawMessage) (any, error) {
				var in struct {
					BBox []float64 `json:"bbox"`
				}
				if err := decode(input, &in); err != nil {
					return nil, err
				}
				bb, err := parseBBox(in.BBox)
				if err != nil {
					return nil, err
				}
				return t.send("map.fit", map[string]any{"bbox": [4]float64{bb.MinLon, bb.MinLat, bb.MaxLon, bb.MaxLat}})
			},
		},
		{
			Name:        "map_fly_to",
			Description: "Move the user's map to a point.",
			Kind:        KindAction,
			Input: llm.Object(
				llm.Field("lon", llm.Number("Longitude, -180 to 180.")),
				llm.Field("lat", llm.Number("Latitude, -90 to 90.")),
				llm.Field("zoom", llm.Optional(llm.Number("Map zoom, 0 (world) to 18 (street); null keeps the current zoom."))),
			),
			Run: func(_ context.Context, t *Turn, input json.RawMessage) (any, error) {
				var in struct {
					Lon  *float64 `json:"lon"`
					Lat  *float64 `json:"lat"`
					Zoom *float64 `json:"zoom"`
				}
				if err := decode(input, &in); err != nil {
					return nil, err
				}
				if in.Lon == nil || in.Lat == nil {
					return nil, inputErr("lon and lat are required")
				}
				lon, lat := *in.Lon, *in.Lat
				if !finite(lon) || lon < -180 || lon > 180 || !finite(lat) || lat < -90 || lat > 90 {
					return nil, inputErr("lon must be -180 to 180 and lat -90 to 90")
				}
				if in.Zoom != nil && (!finite(*in.Zoom) || *in.Zoom < 0 || *in.Zoom > 18) {
					return nil, inputErr("zoom must be 0 to 18")
				}
				return t.send("map.flyTo", map[string]any{"lon": lon, "lat": lat, "zoom": in.Zoom})
			},
		},
		{
			Name: "filters_set",
			Description: "Change the user's map filters. Null leaves a filter as it is. The user can undo it; " +
				"only change filters when the user asked to see something the current filters hide.",
			Kind: KindAction,
			Input: llm.Object(
				llm.Field("types", llm.Optional(llm.Array("Event types to show.", llm.String("", allTypes()...)))),
				llm.Field("minimumSeverity", llm.Optional(llm.String("Lowest severity shown.", "minor", "moderate", "severe", "extreme"))),
				llm.Field("kinds", llm.Optional(llm.Array("Kinds to show.", llm.String("", "observed", "warning", "forecast", "detection")))),
				llm.Field("window", llm.Optional(llm.String("How far back.", windows...))),
				llm.Field("includeResolved", llm.Optional(llm.Boolean("Also show ended events."))),
			),
			Run: func(_ context.Context, t *Turn, input json.RawMessage) (any, error) {
				var in struct {
					Types           []string `json:"types"`
					MinimumSeverity *string  `json:"minimumSeverity"`
					Kinds           []string `json:"kinds"`
					Window          *string  `json:"window"`
					IncludeResolved *bool    `json:"includeResolved"`
				}
				if err := decode(input, &in); err != nil {
					return nil, err
				}
				all := allTypes()
				for _, s := range in.Types {
					if !slices.Contains(all, s) {
						return nil, inputErr("unknown type %q", s)
					}
				}
				for _, s := range in.Kinds {
					if !slices.Contains([]string{"observed", "warning", "forecast", "detection"}, s) {
						return nil, inputErr("unknown kind %q", s)
					}
				}
				if in.MinimumSeverity != nil && !slices.Contains([]string{"minor", "moderate", "severe", "extreme"}, *in.MinimumSeverity) {
					return nil, inputErr("unknown severity %q", *in.MinimumSeverity)
				}
				if in.Window != nil && !slices.Contains(windows, *in.Window) {
					return nil, inputErr("window must be one of %s", strings.Join(windows, ", "))
				}
				if in.Types == nil && in.MinimumSeverity == nil && in.Kinds == nil && in.Window == nil && in.IncludeResolved == nil {
					return nil, inputErr("nothing to change")
				}
				return t.send("filters.set", map[string]any{
					"types": in.Types, "minimumSeverity": in.MinimumSeverity, "kinds": in.Kinds,
					"window": in.Window, "includeResolved": in.IncludeResolved,
				})
			},
		},
		{
			Name: "layer_set",
			Description: "Turn a map layer on or off: satellite heat detections, armed conflicts, live flights, " +
				"military bases or historic sites.",
			Kind: KindAction,
			Input: llm.Object(
				llm.Field("layer", llm.String("", layers...)),
				llm.Field("on", llm.Boolean("")),
			),
			Run: func(_ context.Context, t *Turn, input json.RawMessage) (any, error) {
				var in struct {
					Layer string `json:"layer"`
					On    *bool  `json:"on"`
				}
				if err := decode(input, &in); err != nil {
					return nil, err
				}
				if !slices.Contains(layers, in.Layer) {
					return nil, inputErr("layer must be one of %s", strings.Join(layers, ", "))
				}
				if in.On == nil {
					return nil, inputErr("on is required")
				}
				return t.sendAs("layer.set:"+in.Layer, "layer.set", map[string]any{"layer": in.Layer, "on": *in.On})
			},
		},
		{
			Name:        "event_open",
			Description: "Open an event's detail panel in the app.",
			Kind:        KindAction,
			Input:       llm.Object(llm.Field("id", llm.String("The event id."))),
			Run: func(_ context.Context, t *Turn, input json.RawMessage) (any, error) {
				var in struct {
					ID string `json:"id"`
				}
				if err := decode(input, &in); err != nil {
					return nil, err
				}
				id, err := uuid.Parse(strings.TrimSpace(in.ID))
				if err != nil {
					return nil, inputErr("id must be an event id")
				}
				if len(t.known(id.String())) == 0 {
					return nil, inputErr("no tool returned that event: look it up with get_event first")
				}
				t.point(id.String())
				return t.send("event.open", map[string]any{"id": id.String()})
			},
		},
		{
			Name:        "country_open",
			Description: "Open a country's page in the app.",
			Kind:        KindAction,
			Input:       llm.Object(llm.Field("iso2", llm.String("ISO 3166-1 alpha-2 code."))),
			Run: func(_ context.Context, t *Turn, input json.RawMessage) (any, error) {
				var in struct {
					ISO2 string `json:"iso2"`
				}
				if err := decode(input, &in); err != nil {
					return nil, err
				}
				iso2, err := params.Country(url.Values{"country": {in.ISO2}})
				if err != nil {
					return nil, err
				}
				if iso2 == "" {
					return nil, inputErr("iso2 is required")
				}
				return t.send("country.open", map[string]any{"iso2": iso2})
			},
		},
		{
			Name: "events_highlight",
			Description: "Point at the events your answer is about: they are ringed on the map and listed under the answer " +
				"as taps. Call it once, before answering, whenever the answer is about specific events. Never write event ids in the answer.",
			Kind:  KindAction,
			Input: llm.Object(llm.Field("ids", llm.Array("Event ids, at most 50.", llm.String("")))),
			Run: func(_ context.Context, t *Turn, input json.RawMessage) (any, error) {
				var in struct {
					IDs []string `json:"ids"`
				}
				if err := decode(input, &in); err != nil {
					return nil, err
				}
				if len(in.IDs) == 0 || len(in.IDs) > maxHighlight {
					return nil, inputErr("ids must hold 1 to %d event ids", maxHighlight)
				}
				ids := make([]string, 0, len(in.IDs))
				for _, s := range in.IDs {
					id, err := uuid.Parse(strings.TrimSpace(s))
					if err != nil {
						return nil, inputErr("%q is not an event id", s)
					}
					ids = append(ids, id.String())
				}
				if ids = t.known(ids...); len(ids) == 0 {
					return nil, inputErr("no tool returned these events: search for them first")
				}
				t.point(ids...)
				res, err := t.send("events.highlight", map[string]any{"ids": ids})
				if err == nil && isNotAvailable(res) {
					return map[string]string{"result": "listed under the answer; this app cannot ring them on the map"}, nil
				}
				return res, err
			},
		},
	}
}

// notAvailable answers an action the client cannot apply.
var notAvailable = map[string]string{"result": "not available in this app"}

func isNotAvailable(v any) bool {
	m, ok := v.(map[string]string)
	return ok && m["result"] == notAvailable["result"]
}

// send delivers an action if the client applies it.
func (t *Turn) send(typ string, fields map[string]any) (any, error) {
	return t.sendAs(typ, typ, fields)
}

// sendAs delivers an action if the client lists capability.
func (t *Turn) sendAs(capability, typ string, fields map[string]any) (any, error) {
	if !t.Can(capability) {
		return notAvailable, nil
	}
	if t.act != nil {
		if err := t.act(Action{Type: typ, Fields: fields}); err != nil {
			t.fail(err)
			return nil, err
		}
	}
	t.mu.Lock()
	t.acted = true
	t.mu.Unlock()
	return map[string]string{"result": "done"}, nil
}

func finite(f float64) bool { return !math.IsNaN(f) && !math.IsInf(f, 0) }
