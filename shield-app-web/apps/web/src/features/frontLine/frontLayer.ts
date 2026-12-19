import type { Feature, FeatureCollection } from "geojson";
import type {
  FillLayerSpecification,
  FilterSpecification,
  LineLayerSpecification,
  GeoJSONSourceSpecification,
} from "maplibre-gl";

import { alphaTokens, colorTokens } from "@/design/tokens.gen.ts";
import type { FrontWeek } from "@/domain/frontLine.ts";
import { changeCodes } from "@/domain/frontLine.ts";

/**
 * Front line changes (Ukraine) on the canvas (spec §6.2). Each place keeps its own shape and thin
 * border, so nothing merges into a line. Every shape carries a code per day; moving the slider only
 * swaps the filters (`frontFilters`), with no new data for the map to cut into tiles.
 */

const FRONT_SOURCE = "front-line";
const FRONT_HELD = "front-held";
const FRONT_CONTESTED = "front-contested";
const FRONT_TO_RUSSIA = "front-to-russia";
const FRONT_TO_UKRAINE = "front-to-ukraine";
const FRONT_BORDER = "front-border";
const FRONT_TO_RUSSIA_LINE = "front-to-russia-line";
const FRONT_TO_UKRAINE_LINE = "front-to-ukraine-line";
/** A press opens the day's detail only on a place that changed that day. */
const FRONT_CLICK_LAYERS: readonly string[] = [FRONT_TO_RUSSIA, FRONT_TO_UKRAINE];
const HATCH_IMAGE = "front-hatch";

const BORDER_WIDTH = 0.5;
const OUTLINE_WIDTH = 2;

interface FrontProperties {
  id: number;
  name: string;
  /** Who held it, one character per day: R, C or U. */
  held: string;
  /** What changed, one character per day: R, U or -. */
  changed: string;
}

function placeId(feature: Feature): number | undefined {
  const raw: unknown = feature.id ?? feature.properties?.["id"];
  return typeof raw === "number" && Number.isInteger(raw) ? raw : undefined;
}

/** The shapes this week draws: each with its codes, and only those held, contested or changed on some day. */
function frontFeatures(week: FrontWeek, shapes: FeatureCollection): FeatureCollection {
  const allUkraine = "U".repeat(week.days.length);
  const features: Feature[] = [];
  for (const feature of shapes.features) {
    const id = placeId(feature);
    if (id !== undefined) {
      const holds = week.holds.get(id) ?? allUkraine;
      const changes = changeCodes(week, id);
      if (holds !== allUkraine || /[RU]/u.test(changes)) {
        const name: unknown = feature.properties?.["name"];
        const properties: FrontProperties = {
          id,
          name: typeof name === "string" ? name : "",
          held: holds,
          changed: changes,
        };
        features.push({ type: "Feature", id, properties, geometry: feature.geometry });
      }
    }
  }
  return { type: "FeatureCollection", features };
}

type CodeExpression = ["slice", ["get", "held" | "changed"], number, number];

function code(property: "held" | "changed", day: number): CodeExpression {
  return ["slice", ["get", property], day, day + 1];
}

type FrontLayerId =
  | typeof FRONT_HELD
  | typeof FRONT_CONTESTED
  | typeof FRONT_TO_RUSSIA
  | typeof FRONT_TO_UKRAINE
  | typeof FRONT_BORDER
  | typeof FRONT_TO_RUSSIA_LINE
  | typeof FRONT_TO_UKRAINE_LINE;

/** Each layer's filter for day `day` (an index into the week's days). */
function frontFilters(day: number): Record<FrontLayerId, FilterSpecification> {
  return {
    [FRONT_HELD]: ["==", code("held", day), "R"],
    [FRONT_CONTESTED]: ["==", code("held", day), "C"],
    [FRONT_TO_RUSSIA]: ["==", code("changed", day), "R"],
    [FRONT_TO_UKRAINE]: ["==", code("changed", day), "U"],
    [FRONT_BORDER]: ["any", ["!=", code("held", day), "U"], ["!=", code("changed", day), "-"]],
    [FRONT_TO_RUSSIA_LINE]: ["==", code("changed", day), "R"],
    [FRONT_TO_UKRAINE_LINE]: ["==", code("changed", day), "U"],
  };
}

function fill(id: FrontLayerId, paint: NonNullable<FillLayerSpecification["paint"]>): FillLayerSpecification {
  return { id, type: "fill", source: FRONT_SOURCE, filter: frontFilters(0)[id], paint };
}

function line(id: FrontLayerId, color: string, width: number): LineLayerSpecification {
  return {
    id,
    type: "line",
    source: FRONT_SOURCE,
    filter: frontFilters(0)[id],
    paint: { "line-color": color, "line-width": width },
  };
}

/** Bottom to top: held, contested, the day's changes, every border, then the changes' outlines. */
function frontLayers(): (FillLayerSpecification | LineLayerSpecification)[] {
  return [
    fill(FRONT_HELD, { "fill-color": colorTokens["front-held"], "fill-opacity": alphaTokens.frontHeld }),
    fill(FRONT_CONTESTED, { "fill-pattern": HATCH_IMAGE }),
    fill(FRONT_TO_RUSSIA, { "fill-color": colorTokens["front-to-russia"], "fill-opacity": alphaTokens.frontChanged }),
    fill(FRONT_TO_UKRAINE, {
      "fill-color": colorTokens["front-to-ukraine"],
      "fill-opacity": alphaTokens.frontChanged,
    }),
    line(FRONT_BORDER, colorTokens["front-border"], BORDER_WIDTH),
    line(FRONT_TO_RUSSIA_LINE, colorTokens["front-to-russia"], OUTLINE_WIDTH),
    line(FRONT_TO_UKRAINE_LINE, colorTokens["front-to-ukraine"], OUTLINE_WIDTH),
  ];
}

interface HatchImage {
  width: number;
  height: number;
  data: Uint8Array;
}

const HATCH_SIZE = 8;
const STRIPE_WIDTH = 2;
const RGBA = 4;
const CHANNEL_MAX = 255;
const HEX_RADIX = 16;
const HEX_BYTE = 2;
/** Where red, green and blue start in `#RRGGBB`. */
const CHANNEL_STARTS = [0, 1, 2].map((index) => 1 + index * HEX_BYTE);

/** Diagonal stripes in a `#RRGGBB` token at the hatch's opacity: a tile MapLibre repeats. */
function hatchImage(color: string, ratio: number): HatchImage {
  const size = HATCH_SIZE * ratio;
  const stripe = STRIPE_WIDTH * ratio;
  const rgb = CHANNEL_STARTS.map((start) => Number.parseInt(color.slice(start, start + HEX_BYTE), HEX_RADIX));
  const alpha = Math.round(CHANNEL_MAX * alphaTokens.frontContested);
  const data = new Uint8Array(size * size * RGBA);
  for (let row = 0; row < size; row += 1) {
    for (let column = 0; column < size; column += 1) {
      if ((column + row) % size < stripe) {
        data.set([...rgb, alpha], (row * size + column) * RGBA);
      }
    }
  }
  return { width: size, height: size, data };
}

/** Under a saved region's outline and every hazard: the places are context, the hazards the subject. */
const UNDER = ["region-fill", "area-fill"] as const;

/** What `addFrontLayers` uses of a map; a MapLibre map is one. */
interface FrontTarget {
  getSource: (id: string) => unknown;
  addSource: (id: string, source: GeoJSONSourceSpecification) => unknown;
  hasImage: (id: string) => boolean;
  addImage: (id: string, image: HatchImage, options: { pixelRatio: number }) => unknown;
  getLayer: (id: string) => unknown;
  addLayer: (layer: FillLayerSpecification | LineLayerSpecification, before?: string) => unknown;
}

const NOTHING: FeatureCollection = { type: "FeatureCollection", features: [] };

/** What the layer does to a map beyond adding itself: set its filters and its data. */
interface FrontCanvas extends FrontTarget {
  setFilter: (id: string, filter: FilterSpecification) => unknown;
  /** The layer's GeoJSON source's data. */
  setData: (data: FeatureCollection) => unknown;
}

/**
 * The hatch, the source and each layer, whichever is missing from this style, under whatever of a
 * region or the hazards is already drawn (they draw later otherwise, so on top). Guarded one by one,
 * so a style swap that interrupted it is completed next time. `ratio`: the screen's pixel ratio, for a sharp hatch.
 */
function addFrontLayers(map: FrontTarget, ratio: number): void {
  if (!map.hasImage(HATCH_IMAGE)) {
    map.addImage(HATCH_IMAGE, hatchImage(colorTokens["front-contested"], ratio), { pixelRatio: ratio });
  }
  if (map.getSource(FRONT_SOURCE) === undefined) {
    map.addSource(FRONT_SOURCE, { type: "geojson", data: NOTHING });
  }
  const below = UNDER.find((id) => map.getLayer(id) !== undefined);
  for (const layer of frontLayers()) {
    if (map.getLayer(layer.id) === undefined) {
      map.addLayer(layer, below);
    }
  }
}

/** Every layer's filter for day `day`: moving the slider changes only these. */
function showDay(map: FrontCanvas, day: number): void {
  for (const [id, filter] of Object.entries(frontFilters(day))) {
    if (map.getLayer(id) !== undefined) {
      map.setFilter(id, filter);
    }
  }
}

/** The layer on a (re)loaded style or with new places: added, filled, and on the chosen day at once. */
interface FrontDraw {
  /** The week's places joined to their cells; none empties the layer. */
  places: FeatureCollection | undefined;
  day: number | undefined;
  /** The screen's pixel ratio, for a sharp hatch. */
  ratio: number;
}

function drawFront(map: FrontCanvas, { places, day, ratio }: FrontDraw): void {
  addFrontLayers(map, ratio);
  map.setData(places ?? NOTHING);
  if (day !== undefined) {
    showDay(map, day);
  }
}

export type { FrontCanvas, FrontProperties };
export {
  addFrontLayers,
  drawFront,
  FRONT_BORDER,
  FRONT_CLICK_LAYERS,
  FRONT_CONTESTED,
  FRONT_HELD,
  FRONT_SOURCE,
  FRONT_TO_RUSSIA,
  FRONT_TO_RUSSIA_LINE,
  FRONT_TO_UKRAINE,
  FRONT_TO_UKRAINE_LINE,
  HATCH_IMAGE,
  frontFeatures,
  frontFilters,
  frontLayers,
  hatchImage,
  showDay,
};
