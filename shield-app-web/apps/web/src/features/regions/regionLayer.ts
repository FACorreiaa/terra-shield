import type { Feature, FeatureCollection, Polygon } from "geojson";
import type { FillLayerSpecification, LineLayerSpecification } from "maplibre-gl";

import { colorTokens } from "@/design/tokens.gen.ts";
import type { Coordinate } from "@/domain/geo.ts";
import { longitudeSpan, unwrapped } from "@/domain/geo.ts";
import type { RegionArea } from "@/domain/regions.ts";

const REGION_SOURCE = "region";
const REGION_FILL = "region-fill";
const REGION_LINE = "region-line";
const FILL_OPACITY = 0.08;
const LINE_WIDTH = 2;
const DASH = { on: 2, off: 1.5 } as const;

function position({ longitude, latitude }: Coordinate): [number, number] {
  return [longitude, latitude];
}

/**
 * The drawn area as a polygon with continuous longitudes, so a box or shape across ±180° stays one
 * shape (MapLibre draws longitudes past 180° on the next world copy). A country has no outline: its
 * boundary isn't in the app, and the map frames it.
 */
function regionFeatures(area: RegionArea | undefined): FeatureCollection {
  if (area === undefined || area.kind === "country") {
    return { type: "FeatureCollection", features: [] };
  }
  let ring: Coordinate[] = [];
  if (area.kind === "box") {
    const { west, south, north } = area.box;
    const east = west + longitudeSpan(area.box);
    ring = [
      { longitude: west, latitude: south },
      { longitude: east, latitude: south },
      { longitude: east, latitude: north },
      { longitude: west, latitude: north },
    ];
  } else {
    ring = unwrapped(area.ring);
  }
  const [first] = ring;
  const closed = first === undefined ? ring : [...ring, first];
  const feature: Feature<Polygon> = {
    type: "Feature",
    properties: {},
    geometry: { type: "Polygon", coordinates: [closed.map((point) => position(point))] },
  };
  return { type: "FeatureCollection", features: [feature] };
}

/** A faint accent fill and a dashed accent line: the region, not a hazard (hazards own severity colours). */
function regionLayers(): [FillLayerSpecification, LineLayerSpecification] {
  return [
    {
      id: REGION_FILL,
      type: "fill",
      source: REGION_SOURCE,
      paint: { "fill-color": colorTokens.accent, "fill-opacity": FILL_OPACITY },
    },
    {
      id: REGION_LINE,
      type: "line",
      source: REGION_SOURCE,
      paint: { "line-color": colorTokens.accent, "line-width": LINE_WIDTH, "line-dasharray": [DASH.on, DASH.off] },
    },
  ];
}

export { REGION_LINE, REGION_SOURCE, regionFeatures, regionLayers };
