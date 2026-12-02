import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { DEFAULT_QUERY } from "@/domain/filters.ts";
import {
  resetFilterPrefsForTests,
  savedFilters,
  setQuery,
  setShowsDetections,
  subscribeFilters,
} from "@/features/filters/filterPrefs.ts";
import { mapPrefs, resetMapPrefsForTests, setProjection } from "@/features/map/mapPrefs.ts";

import { clearLocalData } from "./localData.ts";

/** The live stream's place: the app's own bookkeeping, never cleared with a person's choices. */
const CURSOR_KEY = "shield.live";
/** The stored blob's one-letter version field (`lib/storage`). */
const VERSION_FIELD = "v";

describe(clearLocalData, () => {
  beforeEach(() => {
    localStorage.clear();
    resetFilterPrefsForTests();
    resetMapPrefsForTests();
  });

  afterEach(() => {
    localStorage.clear();
  });

  it("forgets the filters, the layers and the projection, in storage and in this tab", () => {
    setQuery({ ...DEFAULT_QUERY, includeResolved: true });
    setShowsDetections(true);
    setProjection("mercator");
    clearLocalData();
    expect(localStorage.getItem("shield.filters")).toBeNull();
    expect(localStorage.getItem("shield.map")).toBeNull();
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

  it("leaves the live stream's place alone", () => {
    localStorage.setItem(CURSOR_KEY, JSON.stringify({ [VERSION_FIELD]: 1, data: { cursor: "42" } }));
    clearLocalData();
    expect(localStorage.getItem(CURSOR_KEY)).not.toBeNull();
  });
});
