import { describe, expect, it } from "vite-plus/test";

import { framePoint, thumbnailFrame } from "./thumbnailFrame.ts";

describe(thumbnailFrame, () => {
  it("is twice as wide as tall, around the box with room", () => {
    const frame = thumbnailFrame({ west: -10, south: 36, east: -6, north: 42 });
    expect(frame.width).toBeCloseTo(frame.height * 2);
    expect(frame.left).toBeLessThan(-10);
    expect(frame.left + frame.width).toBeGreaterThan(-6);
    expect(frame.top).toBeLessThan(-42);
    expect(frame.top + frame.height).toBeGreaterThan(-36);
  });

  it("runs past 180° for a box across it, and places points east of it on the right", () => {
    const frame = thumbnailFrame({ west: 175, south: -20, east: -175, north: -15 });
    expect(frame.left).toBeLessThan(175);
    expect(frame.left + frame.width).toBeGreaterThan(185);
    expect(framePoint(frame, { longitude: -178, latitude: -18 }).left).toBe(182);
  });

  it("stays inside the poles", () => {
    const frame = thumbnailFrame({ west: -60, south: 70, east: 20, north: 84 });
    expect(frame.top).toBeGreaterThanOrEqual(-90);
  });
});
