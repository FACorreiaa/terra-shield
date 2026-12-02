import type { Map as MapLibreMap } from "maplibre-gl";
import { describe, expect, it, vi } from "vite-plus/test";

import { fitBox } from "./fitBox.ts";
import { setMapInsets } from "./mapInsets.ts";

const OPTIONS = { breathingRoom: 0, maxZoom: 8 } as const;

type Fake = Parameters<typeof fitBox>[0];

interface FakeOptions {
  /** The latitude `cameraForBounds` answers for. */
  centerLatitude?: number;
  /** What the last camera move left on the map. */
  padding?: { top: number; right: number; bottom: number; left: number };
}

function fakeMap(
  projection: "mercator" | "globe",
  { centerLatitude = 47, padding = { top: 0, right: 0, bottom: 0, left: 0 } }: FakeOptions = {},
): Fake & {
  fitBounds: ReturnType<typeof vi.fn<MapLibreMap["fitBounds"]>>;
  easeTo: ReturnType<typeof vi.fn<MapLibreMap["easeTo"]>>;
  cameraForBounds: ReturnType<typeof vi.fn<MapLibreMap["cameraForBounds"]>>;
} {
  return {
    fitBounds: vi.fn<MapLibreMap["fitBounds"]>(),
    easeTo: vi.fn<MapLibreMap["easeTo"]>(),
    cameraForBounds: vi.fn<MapLibreMap["cameraForBounds"]>(() => ({ zoom: 3, center: [-6, centerLatitude] })),
    getProjection: vi.fn<MapLibreMap["getProjection"]>(() => ({ type: projection })),
    getPadding: vi.fn<MapLibreMap["getPadding"]>(() => padding),
  };
}

function framed(box: { west: number; south: number; east: number; north: number }): unknown {
  const map = fakeMap("mercator");
  fitBox(map, box, OPTIONS);
  return map.fitBounds.mock.calls[0]?.[0];
}

describe(fitBox, () => {
  it("frames an ordinary box as it is", () => {
    expect(framed({ west: -75.6, south: -55.9, east: -66.9, north: -17.5 })).toStrictEqual([
      -75.6, -55.9, -66.9, -17.5,
    ]);
  });

  it("unwraps a box across ±180° so the camera takes the short way", () => {
    expect(framed({ west: 177, south: -21, east: -178, north: -12 })).toStrictEqual([177, -21, 182, -12]);
  });

  it("on the globe, eases to the box's middle at the zoom that fits it there", () => {
    const map = fakeMap("globe", { centerLatitude: 0 });
    fitBox(map, { west: -34, south: 50, east: 22, north: 70 }, OPTIONS);
    expect(map.fitBounds).not.toHaveBeenCalled();
    const camera = map.easeTo.mock.calls[0]?.[0];
    expect(camera).toMatchObject({ center: [-6, 60] });
    // cos(60°) / cos(0°) is a half: one zoom level out from what fits at the equator.
    expect(camera?.zoom).toBeCloseTo(2);
  });

  it("passes only the padding the map doesn't already have, and leaves the insets on it", () => {
    setMapInsets({ top: 100, right: 0, bottom: 400, left: 0 });
    const map = fakeMap("globe", { padding: { top: 100, right: 0, bottom: 400, left: 0 } });
    fitBox(map, { west: -10, south: 37, east: -6, north: 42 }, { breathingRoom: 32, maxZoom: 8 });
    expect(map.cameraForBounds.mock.calls[0]?.[1]?.padding).toStrictEqual({ top: 32, right: 32, bottom: 32, left: 32 });
    expect(map.easeTo.mock.calls[0]?.[0]?.padding).toStrictEqual({ top: 100, right: 0, bottom: 400, left: 0 });
    setMapInsets({ top: 0, right: 0, bottom: 0, left: 0 });
  });

  it("widens a single point to half a degree", () => {
    expect(framed({ west: 10, south: 40, east: 10, north: 40 })).toStrictEqual([9.75, 39.75, 10.25, 40.25]);
  });
});
