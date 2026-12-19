import type { PointLike } from "maplibre-gl";

import { AIRCRAFT_LAYER } from "@/features/flights/flightLayer.ts";
import { EVENTS_LAYER } from "@/features/map/eventLayer.ts";

import { FRONT_CLICK_LAYERS } from "./frontLayer.ts";

/** Half the 44 px hit target, as an aircraft's own reach (FlightsOnMap). */
const REACH = 22;

/** What `frontHit` asks of a map; a MapLibre map is one. */
interface HitTarget {
  getLayer: (id: string) => unknown;
  queryRenderedFeatures: (where: PointLike | [PointLike, PointLike], options: { layers: string[] }) => unknown[];
}

/** Any feature of the layers that are on the map, at or around the click. */
function anyAt(map: HitTarget, where: PointLike | [PointLike, PointLike], layers: readonly string[]): boolean {
  const drawn = layers.filter((id) => map.getLayer(id) !== undefined);
  return drawn.length > 0 && map.queryRenderedFeatures(where, { layers: drawn }).length > 0;
}

/**
 * A click, at `[left, top]` pixels on the canvas, lands on a place that changed hands on the chosen day. A hazard marker under it, or an
 * aircraft within reach, wins: they draw above the layer and are what the click means.
 */
function frontHit(map: HitTarget, [left, top]: readonly [number, number]): boolean {
  const at: PointLike = [left, top];
  const around: [PointLike, PointLike] = [
    [left - REACH, top - REACH],
    [left + REACH, top + REACH],
  ];
  if (anyAt(map, at, [EVENTS_LAYER]) || anyAt(map, around, [AIRCRAFT_LAYER])) {
    return false;
  }
  return anyAt(map, at, FRONT_CLICK_LAYERS);
}

export { frontHit };
