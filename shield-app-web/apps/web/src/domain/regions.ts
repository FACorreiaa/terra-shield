/**
 * Saved regions (DESIGN.md §10.4, built browser-local ahead of the Phase 3 gate, owner 2026-11-19):
 * a country, a drawn box or a drawn polygon, each with its own filters and alert preferences. One
 * membership rule serves the cards, the detail and the alerts, so their numbers never disagree:
 * the server's answer for the region's area is a superset, and `inRegion` decides.
 */
import type { EventKind, HazardEvent, Severity } from "@shield/api-client";

import type { CountrySummary } from "./countries.ts";
import type { EventQuery, ListEventsQuery } from "./filters.ts";
import { DEFAULT_QUERY, EVENT_KINDS, matches, toApiQuery } from "./filters.ts";
import type { Coordinate, GeoBox } from "./geo.ts";
import { contains, unwrapped, wrapLongitude } from "./geo.ts";
import type { EventType } from "./taxonomy.ts";
import { compareSeverity, HAZARD_TYPES, isAtLeast } from "./taxonomy.ts";

type RegionArea =
  | { kind: "country"; iso2: string; box: GeoBox }
  | { kind: "box"; box: GeoBox }
  | { kind: "polygon"; ring: readonly Coordinate[] };

/** What the region shows (DESIGN.md §10.4); detections are a layer, never a region's. */
interface RegionFilters {
  types: readonly EventType[];
  minimumSeverity: Severity;
  kinds: readonly EventKind[];
}

/** When the region alerts (DESIGN.md §10.5): conservative, nothing below severe. */
interface RegionPrefs {
  minimumSeverity: Severity;
  kinds: readonly EventKind[];
  /** Local "HH:MM" to "HH:MM"; absent when the region never goes quiet. */
  quietHours?: { from: string; to: string };
  /** Extreme alerts come through quiet hours (opt-in). */
  extremeBypass: boolean;
  /** The browser's own notifications, asked for only when switched on. */
  notify: boolean;
}

interface Region {
  id: string;
  name: string;
  area: RegionArea;
  filters: RegionFilters;
  prefs: RegionPrefs;
  createdAt: string;
}

/** How a region reads on its card: lower bounds when the server cut the answer short. */
interface RegionSummary {
  active: number;
  severePlus: number;
  warnings: number;
  isLowerBound: boolean;
  highest: Severity | undefined;
  /** The event updated last, for the card's last line. */
  latest: HazardEvent | undefined;
}

const MAX_REGIONS = 25;
const MAX_NAME = 60;
/** The server's largest page (`limit` above it is a 400). */
const REGION_LIMIT = 2000;
/** A shape has at least three corners. */
const MIN_RING = 3;
const FULL_TURN = 360;
/** A point, and the same point a turn either side, against a ring that may run past ±180°. */
const TURNS = [-FULL_TURN, 0, FULL_TURN] as const;

/** Official warnings + observed, moderate and up, every hazard type (DESIGN.md §10.4). */
const DEFAULT_FILTERS: RegionFilters = {
  types: HAZARD_TYPES,
  minimumSeverity: "moderate",
  kinds: ["observed", "warning"],
};

const DEFAULT_PREFS: RegionPrefs = {
  minimumSeverity: "severe",
  kinds: ["warning", "observed"],
  extremeBypass: false,
  notify: false,
};

/** The filters as the map's query, for its filter controls: active events, any age. */
function filtersQuery(filters: RegionFilters): EventQuery {
  return {
    ...DEFAULT_QUERY,
    types: new Set(filters.types),
    minimumSeverity: filters.minimumSeverity,
    kinds: new Set(filters.kinds),
    windowSeconds: undefined,
  };
}

/** The region's filters as the map's query, with its country when it is one. */
function regionQuery(region: Pick<Region, "area" | "filters">): EventQuery {
  return {
    ...filtersQuery(region.filters),
    country: region.area.kind === "country" ? region.area.iso2 : undefined,
  };
}

/** The smallest box around a ring, across ±180° when the ring crosses it. */
function ringBox(ring: readonly Coordinate[]): GeoBox {
  const line = unwrapped(ring);
  const longitudes = line.map((point) => point.longitude);
  const latitudes = line.map((point) => point.latitude);
  return {
    west: wrapLongitude(Math.min(...longitudes)),
    south: Math.min(...latitudes),
    east: wrapLongitude(Math.max(...longitudes)),
    north: Math.max(...latitudes),
  };
}

/** The box that frames the region and that the server is asked about. */
function areaBox(area: RegionArea): GeoBox {
  return area.kind === "polygon" ? ringBox(area.ring) : area.box;
}

/** `GET /v1/events` for the region: its filters, and its country or its box. */
function regionRequest(region: Pick<Region, "area" | "filters">): ListEventsQuery {
  const query = toApiQuery(regionQuery(region));
  if (region.area.kind === "country") {
    return { ...query, limit: REGION_LIMIT };
  }
  const { west, south, east, north } = areaBox(region.area);
  return { ...query, bbox: [west, south, east, north].join(","), limit: REGION_LIMIT };
}

/** Even-odd ray casting on a ring with continuous longitudes, tried a turn either side. */
function inRing(ring: readonly Coordinate[], point: Coordinate): boolean {
  const line = unwrapped(ring);
  return TURNS.some((shift) => {
    const longitude = point.longitude + shift;
    let inside = false;
    for (let index = 0, last = line.length - 1; index < line.length; last = index, index += 1) {
      const here = line[index];
      const there = line[last];
      if (
        here !== undefined &&
        there !== undefined &&
        here.latitude > point.latitude !== there.latitude > point.latitude
      ) {
        const crossing =
          ((there.longitude - here.longitude) * (point.latitude - here.latitude)) / (there.latitude - here.latitude) +
          here.longitude;
        inside = longitude < crossing ? !inside : inside;
      }
    }
    return inside;
  });
}

/** Whether the event lies in the area: by its countries for a country, by its centroid when drawn. */
function areaContains(area: RegionArea, event: Pick<HazardEvent, "centroid" | "countries">): boolean {
  if (area.kind === "country") {
    return event.countries.some((country) => country.iso2 === area.iso2);
  }
  if (area.kind === "box") {
    return contains(area.box, event.centroid);
  }
  return area.ring.length >= MIN_RING && inRing(area.ring, event.centroid);
}

/** The one rule: in the area and through the region's filters. */
function inRegion(region: Pick<Region, "area" | "filters">, event: HazardEvent): boolean {
  return areaContains(region.area, event) && matches(regionQuery(region), event);
}

/** What a region shows from the server's answer: its events, by the one rule, and the card's numbers. */
interface RegionAnswer {
  events: HazardEvent[];
  summary: RegionSummary;
}

/** The region's events from the server's answer for it, and the card's numbers from those. */
function regionAnswer(
  region: Pick<Region, "area" | "filters">,
  answer: { events: readonly HazardEvent[]; truncated: boolean },
): RegionAnswer {
  const shown = answer.events.filter((event) => inRegion(region, event));
  const highest = shown
    .map((event) => event.severity)
    .toSorted(compareSeverity)
    .at(-1);
  const [latest] = shown.toSorted((left, right) => Date.parse(right.updatedAt) - Date.parse(left.updatedAt));
  const summary = {
    active: shown.length,
    severePlus: shown.filter((event) => isAtLeast(event.severity, "severe")).length,
    warnings: shown.filter((event) => event.kind === "warning").length,
    isLowerBound: answer.truncated,
    highest,
    latest,
  };
  return { events: shown, summary };
}

/** Most severe first, then by name (DESIGN.md §10.4); a region with nothing comes last. */
function sortRegions<Entry extends { region: Pick<Region, "name">; highest: Severity | undefined }>(
  entries: readonly Entry[],
): Entry[] {
  return entries.toSorted((left, right) => {
    if (left.highest !== right.highest) {
      if (left.highest === undefined) {
        return 1;
      }
      return right.highest === undefined ? -1 : compareSeverity(right.highest, left.highest);
    }
    return left.region.name.localeCompare(right.region.name);
  });
}

/** The region's filters back from the filter controls' query. */
function filtersOf(query: Pick<EventQuery, "types" | "minimumSeverity" | "kinds">): RegionFilters {
  return {
    types: HAZARD_TYPES.filter((type) => query.types.has(type)),
    minimumSeverity: query.minimumSeverity,
    kinds: EVENT_KINDS.filter((kind) => query.kinds.has(kind)),
  };
}

/** The events as the type × severity counts the matrix reads (a country's summary has them from the server). */
type SeverityCount = CountrySummary["counts"][number];

function regionCounts(events: readonly HazardEvent[]): SeverityCount[] {
  const counts = new Map<string, SeverityCount>();
  for (const event of events) {
    const key = `${event.type}/${event.severity}`;
    const cell = counts.get(key) ?? { type: event.type, severity: event.severity, count: 0 };
    cell.count += 1;
    counts.set(key, cell);
  }
  return [...counts.values()];
}

/** A name to save: trimmed, never empty, at most 60 characters. */
function regionName(raw: string): string | undefined {
  const name = raw.trim().slice(0, MAX_NAME);
  return name === "" ? undefined : name;
}

export type { Region, RegionAnswer, RegionArea, RegionFilters, RegionPrefs, RegionSummary };
export {
  MIN_RING,
  areaBox,
  areaContains,
  DEFAULT_FILTERS,
  DEFAULT_PREFS,
  filtersOf,
  filtersQuery,
  inRegion,
  MAX_NAME,
  MAX_REGIONS,
  regionCounts,
  regionName,
  regionQuery,
  regionRequest,
  regionAnswer,
  sortRegions,
};
