import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import type { Region } from "@/domain/regions.ts";
import { DEFAULT_FILTERS, DEFAULT_PREFS, MAX_REGIONS } from "@/domain/regions.ts";

import {
  addRegion,
  clearRegions,
  regions,
  removeRegion,
  resetRegionsForTests,
  subscribeRegions,
  updateRegion,
} from "./regionStore.ts";

const KEY = "shield.regions";
/** The stored blob's one-letter version field (`lib/storage`). */
const VERSION_FIELD = "v";

function stored(version: number, data: unknown): string {
  return JSON.stringify({ [VERSION_FIELD]: version, data });
}

function region(id: string, overrides: Partial<Region> = {}): Region {
  return {
    id,
    name: `Region ${id}`,
    area: { kind: "box", box: { west: -10, south: 37, east: -8, north: 40 } },
    filters: DEFAULT_FILTERS,
    prefs: DEFAULT_PREFS,
    createdAt: "2026-12-02T10:00:00Z",
    ...overrides,
  };
}

describe("region store", () => {
  beforeEach(() => {
    localStorage.clear();
    resetRegionsForTests();
  });

  afterEach(() => {
    localStorage.clear();
  });

  it("keeps a region across a reload, quiet hours and a polygon included", () => {
    const shaped = region("a", {
      area: {
        kind: "polygon",
        ring: [
          { longitude: 170, latitude: -10 },
          { longitude: -170, latitude: -10 },
          { longitude: 180, latitude: 10 },
        ],
      },
      prefs: { ...DEFAULT_PREFS, quietHours: { from: "22:00", to: "07:00" }, extremeBypass: true },
    });
    expect(addRegion(shaped)).toBe(true);
    resetRegionsForTests();
    expect(regions()).toStrictEqual([shaped]);
  });

  it("keeps at most 25", () => {
    for (let index = 0; index < MAX_REGIONS; index += 1) {
      const added = addRegion(region(String(index)));
      expect(added).toBe(true);
    }
    expect(addRegion(region("one too many"))).toBe(false);
    expect(regions()).toHaveLength(MAX_REGIONS);
  });

  it("updates and removes by id", () => {
    addRegion(region("a"));
    addRegion(region("b"));
    updateRegion(region("a", { name: "Home" }));
    removeRegion("b");
    expect(regions().map((each) => each.name)).toStrictEqual(["Home"]);
  });

  it("reads corrupt, old or unknown data as no regions, never a crash", () => {
    for (const raw of ["{not json", stored(0, [region("a")]), stored(1, [{ id: "a" }]), stored(1, "nope")]) {
      localStorage.setItem(KEY, raw);
      resetRegionsForTests();
      expect(regions()).toStrictEqual([]);
    }
  });

  it("skips a region it can't read and keeps the others", () => {
    localStorage.setItem(KEY, stored(1, [{ id: "newer", area: { kind: "circle" } }, region("a")]));
    resetRegionsForTests();
    expect(regions().map((each) => each.id)).toStrictEqual(["a"]);
  });

  it("drops a hazard type it doesn't know from a region's filters", () => {
    const filters = { ...DEFAULT_FILTERS, types: ["flood", "meteor"] };
    localStorage.setItem(KEY, stored(1, [{ ...region("a"), filters }]));
    resetRegionsForTests();
    expect(regions()[0]?.filters.types).toStrictEqual(["flood"]);
  });

  it("keeps a blob it couldn't read aside before writing over it", () => {
    const newer = stored(2, [{ id: "from a newer tab" }]);
    localStorage.setItem(KEY, newer);
    resetRegionsForTests();
    addRegion(region("a"));
    expect(localStorage.getItem("shield.regions.unread")).toBe(newer);
    expect(regions().map((each) => each.id)).toStrictEqual(["a"]);
  });

  it("adds to what another tab saved, not to a stale list", () => {
    addRegion(region("a"));
    localStorage.setItem(KEY, stored(1, [region("a"), region("b")]));
    addRegion(region("c"));
    expect(regions().map((each) => each.id)).toStrictEqual(["a", "b", "c"]);
  });

  it("clears here at once and in storage", () => {
    addRegion(region("a"));
    const listener = vi.fn<() => void>();
    const stop = subscribeRegions(listener);
    clearRegions();
    stop();
    expect(regions()).toStrictEqual([]);
    expect(localStorage.getItem(KEY)).toBeNull();
    expect(listener.mock.calls.length).toBeGreaterThan(0);
  });
});
