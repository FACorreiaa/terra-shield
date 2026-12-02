import type { LngLatLike, Map as MapLibreMap, PaddingOptions } from "maplibre-gl";

import type { GeoBox } from "@/domain/geo.ts";

import { insetsPlus, mapInsets } from "./mapInsets.ts";

const FULL_TURN = 360;
/** A box is never framed narrower than this, in degrees, so one event is not a zoom to a street (HazardMapView.swift). */
const MIN_SPAN_DEG = 0.5;
const HALF = 2;

interface FitOptions {
  /** Pixels kept clear around the box, inside the chrome's insets. */
  breathingRoom: number;
  maxZoom: number;
}

/** `[low, high]`, widened about its middle to at least the minimum span. */
function widened(low: number, high: number): [number, number] {
  if (high - low >= MIN_SPAN_DEG) {
    return [low, high];
  }
  const middle = (low + high) / HALF;
  return [middle - MIN_SPAN_DEG / HALF, middle + MIN_SPAN_DEG / HALF];
}

/** Near the poles the factor would run away; Mercator's own limit. */
const MAX_LATITUDE = 85;
const DEGREES_PER_RADIAN = FULL_TURN / HALF / Math.PI;

function cosine(latitude: number): number {
  return Math.cos(Math.min(Math.abs(latitude), MAX_LATITUDE) / DEGREES_PER_RADIAN);
}

/**
 * `cameraForBounds` gives a zoom that is right at the latitude of the centre it returns; the globe
 * draws a zoom larger by 1/cos(latitude), so moving the centre to the box's middle changes the zoom
 * by MapLibre's own `getZoomAdjustment`: log2(cos(to) / cos(from)).
 */
function globeZoom(zoom: number, from: number, to: number): number {
  return zoom + Math.log2(cosine(to) / cosine(from));
}

const LATITUDE_INDEX = 1;

/** The latitude of any of MapLibre's ways to write a point. */
function latitudeOf(center: LngLatLike): number {
  return Array.isArray(center) ? (center[LATITUDE_INDEX] ?? 0) : center.lat;
}

type FitTarget = Pick<MapLibreMap, "fitBounds" | "cameraForBounds" | "easeTo" | "getProjection" | "getPadding">;
type Side = "top" | "right" | "bottom" | "left";
const SIDES: readonly Side[] = ["top", "right", "bottom", "left"];

/**
 * A fit's padding is added to the map's own (MapLibre), which the last camera move left behind:
 * only what is missing from the chrome's insets plus the breathing room is passed.
 */
function missingPadding(map: Pick<MapLibreMap, "getPadding">, breathingRoom: number): Required<PaddingOptions> {
  const wanted = insetsPlus(breathingRoom);
  const current = map.getPadding();
  const missing = { top: 0, right: 0, bottom: 0, left: 0 };
  for (const side of SIDES) {
    missing[side] = Math.max(0, (wanted[side] ?? 0) - (current[side] ?? 0));
  }
  return missing;
}

/**
 * Frames `box` in the visible part of the map; a box across ±180° is unwrapped so the camera takes
 * the short way. On the globe, `fitBounds` lands far south of a box when the padding is large (the
 * phone's sheet, MapLibre 6): there the zoom comes from `cameraForBounds`, corrected for the
 * latitude, and the camera eases to the box's middle, centred inside the chrome's insets.
 */
function fitBox(map: FitTarget, box: GeoBox, { breathingRoom, maxZoom }: FitOptions): void {
  const [west, east] = widened(box.west, box.east < box.west ? box.east + FULL_TURN : box.east);
  const [south, north] = widened(box.south, box.north);
  const bounds: [number, number, number, number] = [west, south, east, north];
  const padding = missingPadding(map, breathingRoom);
  if (map.getProjection()?.type !== "globe") {
    map.fitBounds(bounds, { padding, maxZoom });
    return;
  }
  const latitude = (south + north) / HALF;
  const camera = map.cameraForBounds(bounds, { padding, maxZoom });
  const from = camera?.center === undefined ? latitude : latitudeOf(camera.center);
  const zoom = camera?.zoom === undefined ? undefined : Math.min(maxZoom, globeZoom(camera.zoom, from, latitude));
  map.easeTo({
    center: [(west + east) / HALF, latitude],
    ...(zoom === undefined ? {} : { zoom }),
    bearing: 0,
    padding: mapInsets(),
  });
}

export type { FitOptions };
export { fitBox };
