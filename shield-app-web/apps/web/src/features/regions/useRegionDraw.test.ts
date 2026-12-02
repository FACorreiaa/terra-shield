import { describe, expect, it } from "vite-plus/test";

import { drawnArea } from "./useRegionDraw.ts";

/** A rectangle as terra-draw hands it back: one closed ring of [longitude, latitude]. */
function rectangle([west, south, east, north]: readonly [number, number, number, number]): number[][][] {
  return [
    [
      [west, south],
      [east, south],
      [east, north],
      [west, north],
      [west, south],
    ],
  ];
}

describe("drawn area", () => {
  it("keeps a box wider than 180° as drawn, not the shorter way round", () => {
    expect(drawnArea("box", rectangle([-150, -10, 100, 10]))).toStrictEqual({
      kind: "box",
      box: { west: -150, south: -10, east: 100, north: 10 },
    });
  });

  it("keeps a box dragged across ±180° crossing it", () => {
    expect(drawnArea("box", rectangle([170, -10, 190, 10]))).toStrictEqual({
      kind: "box",
      box: { west: 170, south: -10, east: -170, north: 10 },
    });
  });

  it("reads a box once round the world or more as the whole world", () => {
    expect(drawnArea("box", rectangle([-200, -10, 200, 10]))).toStrictEqual({
      kind: "box",
      box: { west: -180, south: -10, east: 180, north: 10 },
    });
  });

  it("takes a closed shape's corners without the repeated first one", () => {
    const ring = [
      [0, 0],
      [10, 0],
      [5, 8],
      [0, 0],
    ];
    expect(drawnArea("polygon", [ring])).toStrictEqual({
      kind: "polygon",
      ring: [
        { longitude: 0, latitude: 0 },
        { longitude: 10, latitude: 0 },
        { longitude: 5, latitude: 8 },
      ],
    });
  });

  it("refuses a ring that doesn't close, and one too small to be an area", () => {
    const open = [
      [0, 0],
      [10, 0],
      [5, 8],
      [1, 1],
    ];
    expect(drawnArea("polygon", [open])).toBeUndefined();
    expect(drawnArea("box", rectangle([10, 10, 10.001, 10.001]))).toBeUndefined();
    expect(drawnArea("box", "not a shape")).toBeUndefined();
  });
});
