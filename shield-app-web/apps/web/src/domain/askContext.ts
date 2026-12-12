import { WINDOW_WORDS } from "./askFilters.ts";
import type { EventQuery } from "./filters.ts";
import { WINDOWS } from "./filters.ts";
import type { Region } from "./regions.ts";
import { areaBox } from "./regions.ts";
import { HAZARD_TYPES } from "./taxonomy.ts";

/**
 * The app's state as Ask reads it, sent with every message (docs/agent.md "Request body"). Never an
 * identity, never a location: the web has no Locate. Saved regions go as a name and a box only.
 */

type Bbox = [number, number, number, number];

interface AskState {
  /** The view as the map reports it: "w,s,e,n", or undefined for the whole world. */
  bbox: string | undefined;
  zoom: number;
  projection: string;
  query: EventQuery;
  layers: { detections: boolean; conflicts: boolean; flights: boolean };
  selection: { eventId: string | undefined; aircraftHex: string | undefined };
  page: { country: string | undefined; region: string | undefined };
  regions: readonly Region[];
}

const BOX_SIDES = 4;

function parseBbox(bbox: string | undefined): Bbox | undefined {
  const parts = bbox?.split(",").map(Number);
  if (parts?.length !== BOX_SIDES || parts.some((part) => !Number.isFinite(part))) {
    return undefined;
  }
  const [west = 0, south = 0, east = 0, north = 0] = parts;
  return [west, south, east, north];
}

function windowWord(seconds: number | undefined): string | undefined {
  const index = seconds === undefined ? -1 : WINDOWS.indexOf(seconds);
  return WINDOW_WORDS[index];
}

/** All types and all kinds go as "any" (`undefined`), so the model doesn't read a long list as a choice. */
function filtersOf(query: EventQuery): Record<string, unknown> {
  const types = HAZARD_TYPES.filter((type) => query.types.has(type));
  return {
    types: types.length === HAZARD_TYPES.length ? undefined : types,
    minimumSeverity: query.minimumSeverity,
    kinds: [...query.kinds].toSorted(),
    window: windowWord(query.windowSeconds),
    includeResolved: query.includeResolved,
  };
}

function regionOf(region: Region): Record<string, unknown> {
  if (region.area.kind === "country") {
    return { name: region.name, country: region.area.iso2 };
  }
  const { west, south, east, north } = areaBox(region.area);
  return { name: region.name, bbox: [west, south, east, north] };
}

/** The `context` for one message. Undefined values drop out when it is sent as JSON, as the server expects. */
function askContext(state: AskState): Record<string, unknown> & { filters: Record<string, unknown> } {
  const { selection, page } = state;
  return {
    bbox: parseBbox(state.bbox),
    zoom: state.zoom,
    projection: state.projection,
    filters: filtersOf(state.query),
    layers: { ...state.layers, bases: false, historic: false },
    selection: { eventId: selection.eventId, aircraftHex: selection.aircraftHex },
    page: { country: page.country?.toUpperCase(), region: page.region },
    regions: state.regions.map((region) => regionOf(region)),
  };
}

export type { AskState };
export { askContext };
