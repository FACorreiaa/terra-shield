import type { CircleLayerSpecification, FilterSpecification, Map as MapLibreMap } from "maplibre-gl";
import { useEffect } from "react";

import { colorTokens } from "@/design/tokens.gen.ts";

import { EVENTS_LAYER, EVENTS_SOURCE } from "./eventLayer.ts";
import { clearHighlight, useHighlight } from "./highlight.ts";

const HIGHLIGHT_LAYER = "events-highlight";
/** Outside the selection ring, so a highlighted event that is also selected shows both. */
const HIGHLIGHT_GAP = 4;
const HIGHLIGHT_WIDTH = 2;

function highlightFilter(ids: readonly string[]): FilterSpecification {
  return ["in", ["get", "id"], ["literal", [...ids]]];
}

/** The answer's ring: like the selection ring, in the accent colour, just outside it. */
function highlightLayer(): CircleLayerSpecification {
  return {
    id: HIGHLIGHT_LAYER,
    type: "circle",
    source: EVENTS_SOURCE,
    filter: highlightFilter([]),
    paint: {
      "circle-radius": ["+", ["get", "ring"], HIGHLIGHT_GAP],
      "circle-opacity": 0,
      "circle-stroke-color": colorTokens.accent,
      "circle-stroke-width": HIGHLIGHT_WIDTH,
    },
  };
}

function ringEvents(map: MapLibreMap, ids: readonly string[]): void {
  if (map.getLayer(EVENTS_LAYER) === undefined) {
    return;
  }
  if (map.getLayer(HIGHLIGHT_LAYER) === undefined) {
    map.addLayer(highlightLayer(), EVENTS_LAYER);
  }
  map.setFilter(HIGHLIGHT_LAYER, highlightFilter(ids));
}

/**
 * Rings the events an Ask answer pointed at, under the markers. Only drawn markers can be ringed: an
 * event inside a cluster, or hidden by the filters, shows no ring until it is drawn. Any tap on the
 * map clears it (docs/agent.md "Client actions").
 */
function useHighlightRing(map: MapLibreMap | undefined, styleEpoch: number): void {
  const ids = useHighlight();
  useEffect(() => {
    if (map === undefined) {
      return undefined;
    }
    map.on("click", clearHighlight);
    return () => {
      map.off("click", clearHighlight);
    };
  }, [map]);
  useEffect(() => {
    if (map === undefined || styleEpoch === 0) {
      return undefined;
    }
    const ring = (): void => {
      ringEvents(map, ids);
    };
    // A fresh style gets its markers from a later effect: ring once they are there.
    if (map.getLayer(EVENTS_LAYER) === undefined) {
      map.once("idle", ring);
      return () => {
        map.off("idle", ring);
      };
    }
    ring();
    return undefined;
  }, [map, styleEpoch, ids]);
}

export { HIGHLIGHT_LAYER, useHighlightRing };
