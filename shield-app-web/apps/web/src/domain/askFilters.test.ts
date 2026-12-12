import { describe, expect, it } from "vite-plus/test";

import { askContext } from "./askContext.ts";
import { filtersAfter } from "./askFilters.ts";
import type { EventQuery } from "./filters.ts";
import { DEFAULT_QUERY } from "./filters.ts";

const ACTION = "filters.set";

describe(filtersAfter, () => {
  it("replaces what the action names and keeps what it leaves null", () => {
    expect.hasAssertions();
    const next = filtersAfter(DEFAULT_QUERY, {
      type: ACTION,
      types: ["earthquake", "tsunami"],
      minimumSeverity: "severe",
      kinds: undefined,
      window: "7d",
      // eslint-disable-next-line unicorn/no-null -- the stream's JSON says null for "unchanged"
      includeResolved: null,
    });
    expect(next).toStrictEqual({
      ...DEFAULT_QUERY,
      types: new Set(["earthquake", "tsunami"]),
      minimumSeverity: "severe",
      windowSeconds: 604_800,
    });
  });

  it("never turns conflicts on, never treats satellite heat as a kind, never empties a list", () => {
    expect.hasAssertions();
    const next = filtersAfter(DEFAULT_QUERY, {
      type: ACTION,
      types: ["conflict", "flood"],
      kinds: ["detection", "warning"],
    });
    expect(next?.types).toStrictEqual(new Set(["flood"]));
    expect(next?.kinds).toStrictEqual(new Set(["warning"]));
    expect(filtersAfter(DEFAULT_QUERY, { type: ACTION, types: ["conflict"], kinds: [] })).toBeUndefined();
  });

  it("is undefined when nothing would change, or every field is unknown", () => {
    expect.hasAssertions();
    expect(
      filtersAfter(DEFAULT_QUERY, { type: ACTION, minimumSeverity: DEFAULT_QUERY.minimumSeverity }),
    ).toBeUndefined();
    expect(filtersAfter(DEFAULT_QUERY, { type: ACTION, minimumSeverity: "apocalyptic", window: "1y" })).toBeUndefined();
  });

  it("is the inverse of what Ask's context says the filters are", () => {
    expect.hasAssertions();
    const chosen: EventQuery = {
      ...DEFAULT_QUERY,
      types: new Set(["storm", "wind"]),
      kinds: new Set(["warning"]),
      minimumSeverity: "moderate",
      windowSeconds: 21_600,
      includeResolved: true,
    };
    const { filters } = askContext({
      bbox: "-10,35,30,60",
      zoom: 3,
      projection: "globe",
      query: chosen,
      layers: { detections: false, conflicts: false, flights: false },
      selection: { eventId: undefined, aircraftHex: undefined },
      page: { country: undefined, region: undefined },
      regions: [],
    });
    expect(filtersAfter(DEFAULT_QUERY, { type: ACTION, ...filters })).toStrictEqual(chosen);
  });
});
