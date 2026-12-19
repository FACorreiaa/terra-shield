import { describe, expect, it } from "vite-plus/test";

import { AIRCRAFT_LAYER } from "@/features/flights/flightLayer.ts";
import { EVENTS_LAYER } from "@/features/map/eventLayer.ts";

import { frontHit } from "./frontHit.ts";
import { FRONT_TO_RUSSIA } from "./frontLayer.ts";

const POINT = [100, 100] as const;

type Target = Parameters<typeof frontHit>[0];

/** A map whose given layers each have one feature under every click. */
function mapWith(hit: readonly string[]): Target {
  const present = {};
  return {
    getLayer: () => present,
    queryRenderedFeatures: (_where, options) => (options.layers.some((layer) => hit.includes(layer)) ? [present] : []),
  };
}

describe(frontHit, () => {
  it("is a hit on a place that changed hands", () => {
    expect(frontHit(mapWith([FRONT_TO_RUSSIA]), POINT)).toBe(true);
  });

  it("misses where nothing changed", () => {
    expect(frontHit(mapWith([]), POINT)).toBe(false);
  });

  it("gives way to a hazard marker under the click", () => {
    expect(frontHit(mapWith([FRONT_TO_RUSSIA, EVENTS_LAYER]), POINT)).toBe(false);
  });

  it("gives way to an aircraft within reach of the click", () => {
    expect(frontHit(mapWith([FRONT_TO_RUSSIA, AIRCRAFT_LAYER]), POINT)).toBe(false);
  });

  it("misses before the layers are on the map", () => {
    const empty: Target = { getLayer: () => undefined, queryRenderedFeatures: () => [{}] };
    expect(frontHit(empty, POINT)).toBe(false);
  });
});
