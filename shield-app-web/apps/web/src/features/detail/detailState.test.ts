import { describe, expect, it } from "vite-plus/test";

import { makeEvent } from "@/domain/testEvents.ts";

import type { EventDetail } from "./detailState.ts";
import { detailState } from "./detailState.ts";

const event = makeEvent();
const detail: EventDetail = {
  ...event,
  geometry: { type: "Point", coordinates: [event.centroid.longitude, event.centroid.latitude] },
  sourceInfo: {
    id: "usgs",
    name: "USGS",
    url: "https://earthquake.usgs.gov",
    license: "Public domain",
    attribution: "U.S. Geological Survey",
    pollIntervalSeconds: 60,
    enabled: true,
  },
  revisions: [],
  related: [],
};

describe(detailState, () => {
  it("loads until the first answer", () => {
    expect(detailState(undefined, false, { last: undefined, related: [] })).toStrictEqual({ kind: "loading" });
  });

  it("shows the detail, and keeps it when a refresh fails", () => {
    const seen = { last: event, related: [] };
    expect(detailState({ found: true, detail }, false, seen)).toStrictEqual({ kind: "loaded", detail });
    expect(detailState({ found: true, detail }, true, seen)).toStrictEqual({ kind: "loaded", detail });
  });

  it("says gone with the event as last seen, or with nothing for a link never seen", () => {
    expect(detailState({ found: false }, false, { last: event, related: [] })).toStrictEqual({
      kind: "gone",
      last: event,
      related: [],
    });
    expect(detailState({ found: false }, false, { last: undefined, related: [] })).toStrictEqual({
      kind: "gone",
      last: undefined,
      related: [],
    });
  });

  it("keeps the other sources' reports when this one is gone: theirs may still be published", () => {
    const related = [
      { id: "b2", source: "usgs-volcano", type: "volcano", kind: "warning", status: "active", title: "Etna" },
    ] as const;
    expect(detailState({ found: false }, false, { last: event, related })).toStrictEqual({
      kind: "gone",
      last: event,
      related,
    });
  });

  it("fails only when nothing ever loaded", () => {
    expect(detailState(undefined, true, { last: event, related: [] })).toStrictEqual({ kind: "failed" });
  });
});
