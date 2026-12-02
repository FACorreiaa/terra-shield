import type { HazardEvent } from "@shield/api-client";
import { describe, expect, it } from "vite-plus/test";

import type { Region, RegionArea } from "./regions.ts";
import {
  areaBox,
  areaContains,
  DEFAULT_FILTERS,
  DEFAULT_PREFS,
  inRegion,
  regionName,
  regionRequest,
  regionAnswer,
  sortRegions,
} from "./regions.ts";
import { makeEvent } from "./testEvents.ts";

function at(longitude: number, latitude: number, overrides: Partial<HazardEvent> = {}): HazardEvent {
  return makeEvent({ centroid: { latitude, longitude }, kind: "warning", ...overrides });
}

function region(area: RegionArea, overrides: Partial<Region> = {}): Region {
  return {
    id: "r1",
    name: "Home",
    area,
    filters: DEFAULT_FILTERS,
    prefs: DEFAULT_PREFS,
    createdAt: "2026-12-02T10:00:00Z",
    ...overrides,
  };
}

const LISBON_BOX: RegionArea = { kind: "box", box: { west: -10, south: 37, east: -8, north: 40 } };
/** Fiji's waters: the box runs from 175° E across ±180° to 175° W. */
const FIJI_BOX: RegionArea = { kind: "box", box: { west: 175, south: -20, east: -175, north: -15 } };
/** A triangle across ±180°, drawn on a flat map as 170° E → 170° W. */
const DATELINE_TRIANGLE: RegionArea = {
  kind: "polygon",
  ring: [
    { longitude: 170, latitude: -10 },
    { longitude: -170, latitude: -10 },
    { longitude: 180, latitude: 10 },
  ],
};
const CHILE: RegionArea = { kind: "country", iso2: "CL", box: { west: -76, south: -56, east: -66, north: -17 } };

describe(areaContains, () => {
  it("takes a drawn box by the event's centroid", () => {
    expect(areaContains(LISBON_BOX, at(-9.1, 38.7))).toBe(true);
    expect(areaContains(LISBON_BOX, at(-7, 38.7))).toBe(false);
  });

  it("takes a box across ±180° on both sides of it", () => {
    expect(areaContains(FIJI_BOX, at(178, -18))).toBe(true);
    expect(areaContains(FIJI_BOX, at(-178, -18))).toBe(true);
    expect(areaContains(FIJI_BOX, at(170, -18))).toBe(false);
  });

  it("takes a polygon by the centroid, across ±180° too", () => {
    expect(areaContains(DATELINE_TRIANGLE, at(179, -5))).toBe(true);
    expect(areaContains(DATELINE_TRIANGLE, at(-179, -5))).toBe(true);
    expect(areaContains(DATELINE_TRIANGLE, at(179, 9))).toBe(false);
    expect(areaContains(DATELINE_TRIANGLE, at(0, 0))).toBe(false);
  });

  it("takes a country by the event's countries, offshore ones included", () => {
    const offshore = at(-72, -33, { countries: [{ iso2: "CL", relation: "nearby" }] });
    expect(areaContains(CHILE, offshore)).toBe(true);
    expect(areaContains(CHILE, at(-70, -30, { countries: [{ iso2: "AR", relation: "within" }] }))).toBe(false);
  });

  it("takes nothing in a ring too short to be a shape", () => {
    const line: RegionArea = {
      kind: "polygon",
      ring: [
        { longitude: 0, latitude: 0 },
        { longitude: 1, latitude: 1 },
      ],
    };
    expect(areaContains(line, at(0.5, 0.5))).toBe(false);
  });
});

describe(inRegion, () => {
  it("applies the region's own filters: warnings and observed, moderate and up", () => {
    const home = region(LISBON_BOX);
    expect(inRegion(home, at(-9, 38.7, { severity: "moderate" }))).toBe(true);
    expect(inRegion(home, at(-9, 38.7, { severity: "minor" }))).toBe(false);
    expect(inRegion(home, at(-9, 38.7, { kind: "forecast" }))).toBe(false);
    expect(inRegion(home, at(-9, 38.7, { status: "resolved" }))).toBe(false);
  });

  it("keeps events of any age: a region shows what is active, not the last 24 h", () => {
    expect(inRegion(region(LISBON_BOX), at(-9, 38.7, { updatedAt: "2002-01-01T00:00:00Z" }))).toBe(true);
  });
});

describe(regionRequest, () => {
  it("asks by country for a country, with the region's filters and the server's largest page", () => {
    const request = regionRequest(region(CHILE));
    expect(request).toMatchObject({ country: "CL", severity: "extreme,moderate,severe", limit: 2000 });
    expect(request.bbox).toBeUndefined();
    expect(request.since).toBeUndefined();
  });

  it("asks by the box around a drawn shape, crossing ±180° as the shape does", () => {
    expect(regionRequest(region(FIJI_BOX)).bbox).toBe("175,-20,-175,-15");
    expect(regionRequest(region(DATELINE_TRIANGLE)).bbox).toBe("170,-10,-170,10");
  });
});

describe(areaBox, () => {
  it("frames a polygon by its ring", () => {
    expect(areaBox(DATELINE_TRIANGLE)).toStrictEqual({ west: 170, south: -10, east: -170, north: 10 });
  });
});

describe(regionAnswer, () => {
  it("counts only what the region shows, and keeps a cut-short answer a lower bound", () => {
    const home = region(LISBON_BOX);
    const answer = {
      events: [
        at(-9, 38.7, { id: "a", severity: "severe", updatedAt: "2026-12-02T09:00:00Z" }),
        at(-9, 38.8, { id: "b", severity: "moderate", updatedAt: "2026-12-02T10:00:00Z" }),
        // In the server's box but outside the polygon's rule, or below the filters.
        at(-9, 38.8, { id: "c", severity: "minor" }),
        at(-20, 38.8, { id: "d", severity: "extreme" }),
      ],
      truncated: true,
    };
    const { events, summary } = regionAnswer(home, answer);
    const { latest, ...counts } = summary;
    expect(events.map((event) => event.id)).toStrictEqual(["a", "b"]);
    expect(counts).toStrictEqual({ active: 2, severePlus: 1, warnings: 2, highest: "severe", isLowerBound: true });
    expect(latest?.id).toBe("b");
  });

  it("has no highest severity when nothing shows", () => {
    expect(regionAnswer(region(LISBON_BOX), { events: [], truncated: false }).summary.highest).toBeUndefined();
  });
});

describe(sortRegions, () => {
  it("puts the most severe first, then sorts by name, with quiet regions last", () => {
    const entries = [
      { region: { name: "Bravo" }, highest: "moderate" as const },
      { region: { name: "Quiet" }, highest: undefined },
      { region: { name: "Alpha" }, highest: "moderate" as const },
      { region: { name: "Zulu" }, highest: "extreme" as const },
    ];
    expect(sortRegions(entries).map((entry) => entry.region.name)).toStrictEqual(["Zulu", "Alpha", "Bravo", "Quiet"]);
  });
});

describe(regionName, () => {
  it("trims, refuses an empty name, and keeps at most 60 characters", () => {
    expect(regionName("  Home  ")).toBe("Home");
    expect(regionName("   ")).toBeUndefined();
    expect(regionName("x".repeat(80))).toHaveLength(60);
  });
});
