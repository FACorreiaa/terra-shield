import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { DEFAULT_QUERY } from "@/domain/filters.ts";
import { DEFAULT_FILTERS, DEFAULT_PREFS } from "@/domain/regions.ts";
import {
  resetFilterPrefsForTests,
  savedFilters,
  setQuery,
  setShowsDetections,
  subscribeFilters,
} from "@/features/filters/filterPrefs.ts";
import { mapPrefs, resetMapPrefsForTests, setProjection } from "@/features/map/mapPrefs.ts";
import { addRegion, regions, resetRegionsForTests } from "@/features/regions/regionStore.ts";

import { clearLocalData } from "./localData.ts";
import { resetTimePrefsForTests, setClockZone, timePrefs } from "./timePrefs.ts";

/** The live stream's place: the app's own bookkeeping, never cleared with a person's choices. */
const CURSOR_KEY = "shield.live";
/** The stored blob's one-letter version field (`lib/storage`). */
const VERSION_FIELD = "v";

describe(clearLocalData, () => {
  beforeEach(() => {
    localStorage.clear();
    resetFilterPrefsForTests();
    resetMapPrefsForTests();
    resetTimePrefsForTests();
    resetRegionsForTests();
  });

  afterEach(() => {
    localStorage.clear();
  });

  it("forgets the filters, the layers, the projection and the clock, in storage and in this tab", () => {
    setQuery({ ...DEFAULT_QUERY, includeResolved: true });
    setShowsDetections(true);
    setProjection("mercator");
    setClockZone("utc");
    clearLocalData();
    const kept = ["shield.filters", "shield.map", "shield.time"].filter((key) => localStorage.getItem(key) !== null);
    expect(kept).toStrictEqual([]);
    expect(timePrefs().zone).toBe("local");
    expect(savedFilters().query.includeResolved).toBe(false);
    expect(savedFilters().showsDetections).toBe(false);
    expect(mapPrefs().projection).toBe("globe");
  });

  it("tells this tab's readers at once: no storage event comes to the tab that cleared", () => {
    const listener = vi.fn<() => void>();
    const stop = subscribeFilters(listener);
    clearLocalData();
    stop();
    expect(listener.mock.calls.length).toBeGreaterThan(0);
  });

  it("keeps the next change from bringing the old choices back", () => {
    setShowsDetections(true);
    setProjection("mercator");
    clearLocalData();
    setQuery(DEFAULT_QUERY);
    expect(savedFilters().showsDetections).toBe(false);
    setProjection("globe");
    expect(mapPrefs().projection).toBe("globe");
  });

  it("forgets the saved regions", () => {
    addRegion({
      id: "r1",
      name: "Home",
      area: { kind: "box", box: { west: -10, south: 37, east: -8, north: 40 } },
      filters: DEFAULT_FILTERS,
      prefs: DEFAULT_PREFS,
      createdAt: "2026-12-02T10:00:00Z",
    });
    clearLocalData();
    expect(regions()).toStrictEqual([]);
    expect(localStorage.getItem("shield.regions")).toBeNull();
  });

  it("leaves the live stream's place alone", () => {
    localStorage.setItem(CURSOR_KEY, JSON.stringify({ [VERSION_FIELD]: 1, data: { cursor: "42" } }));
    clearLocalData();
    expect(localStorage.getItem(CURSOR_KEY)).not.toBeNull();
  });
});
