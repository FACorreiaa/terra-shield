import { describe, expect, it } from "vite-plus/test";

import { askContext } from "./askContext.ts";
import type { AskState } from "./askContext.ts";
import { DEFAULT_QUERY } from "./filters.ts";
import type { Region } from "./regions.ts";
import { DEFAULT_FILTERS, DEFAULT_PREFS } from "./regions.ts";

const home: Region = {
  id: "r1",
  name: "Home",
  area: { kind: "box", box: { west: -9.3, south: 38.6, east: -9, north: 38.8 } },
  filters: DEFAULT_FILTERS,
  prefs: DEFAULT_PREFS,
  createdAt: "2026-12-12T10:00:00Z",
};

const STATE: AskState = {
  bbox: "-10.2,38.4,-8.4,39.2",
  zoom: 8,
  projection: "globe",
  query: DEFAULT_QUERY,
  layers: { detections: true, conflicts: false, flights: false },
  selection: { eventId: undefined, aircraftHex: undefined },
  page: { country: "pt", region: undefined },
  regions: [home],
};

describe(askContext, () => {
  it("sends the view, the filters, the layers, the page and saved regions as name and box", () => {
    const text = JSON.stringify(askContext(STATE));
    const sent: unknown = JSON.parse(text);
    expect(sent).toStrictEqual({
      bbox: [-10.2, 38.4, -8.4, 39.2],
      zoom: 8,
      projection: "globe",
      filters: {
        minimumSeverity: "minor",
        kinds: ["forecast", "observed", "warning"],
        window: "24h",
        includeResolved: false,
      },
      layers: { detections: true, conflicts: false, flights: false, bases: false, historic: false },
      selection: {},
      page: { country: "PT" },
      regions: [{ name: "Home", bbox: [-9.3, 38.6, -9, 38.8] }],
    });
  });

  it("leaves out a whole-world view it can't read", () => {
    expect(askContext({ ...STATE, bbox: undefined })["bbox"]).toBeUndefined();
  });
});
