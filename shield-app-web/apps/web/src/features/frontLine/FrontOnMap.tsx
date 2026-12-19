import type { FeatureCollection } from "geojson";
import type { GeoJSONSource, Map as MapLibreMap } from "maplibre-gl";
import { useEffect } from "react";

import { colorTokens } from "@/design/tokens.gen.ts";
import type { FrontWeek } from "@/domain/frontLine.ts";

import { FRONT_SOURCE, HATCH_IMAGE, frontFeatures, frontFilters, frontLayers, hatchImage } from "./frontLayer.ts";

interface FrontOnMapProps {
  map: MapLibreMap;
  /** Bumped each time the style (re)loads: the layers are added again. */
  styleEpoch: number;
  /** What to draw: nothing while the layer is off, hidden by Replay, or still loading. */
  week: FrontWeek | undefined;
  shapes: FeatureCollection | undefined;
  day: number | undefined;
}

const NOTHING: FeatureCollection = { type: "FeatureCollection", features: [] };
/** Under a saved region's outline and every hazard: the places are context, the hazards the subject. */
const UNDER = ["region-fill", "area-fill"] as const;

function addLayers(map: MapLibreMap): void {
  if (map.getSource(FRONT_SOURCE) !== undefined) {
    return;
  }
  if (!map.hasImage(HATCH_IMAGE)) {
    const ratio = Math.max(1, Math.round(globalThis.devicePixelRatio));
    map.addImage(HATCH_IMAGE, hatchImage(colorTokens["front-contested"], ratio), { pixelRatio: ratio });
  }
  map.addSource(FRONT_SOURCE, { type: "geojson", data: NOTHING });
  const below = UNDER.find((id) => map.getLayer(id) !== undefined);
  for (const layer of frontLayers()) {
    map.addLayer(layer, below);
  }
}

/**
 * Front line changes (Ukraine) on the canvas: the week's places, coloured for the chosen day.
 * Renders nothing itself; the map draws it. New data only when the week or its shapes change; the
 * slider swaps filters.
 */
function FrontOnMap({ map, styleEpoch, week, shapes, day }: FrontOnMapProps): undefined {
  useEffect(() => {
    if (styleEpoch === 0) {
      return;
    }
    try {
      addLayers(map);
      const data = week === undefined || shapes === undefined ? NOTHING : frontFeatures(week, shapes);
      void map.getSource<GeoJSONSource>(FRONT_SOURCE)?.setData(data);
    } catch {
      // A style swapped mid-way (the basemap's fallback) throws; its new epoch draws again.
    }
  }, [map, styleEpoch, week, shapes]);

  useEffect(() => {
    if (styleEpoch === 0 || day === undefined) {
      return;
    }
    try {
      for (const [id, filter] of Object.entries(frontFilters(day))) {
        if (map.getLayer(id) !== undefined) {
          map.setFilter(id, filter);
        }
      }
    } catch {
      // As above: the next style's epoch sets them again.
    }
  }, [map, styleEpoch, day]);
  return undefined;
}

export { FrontOnMap };
