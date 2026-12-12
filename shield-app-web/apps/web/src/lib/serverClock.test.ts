import { afterEach, describe, expect, it } from "vite-plus/test";

import { noteServerTime, resetServerClock, serverNow } from "./serverClock.ts";

const LOCAL = Date.parse("2026-12-03T16:37:20Z");
const MINUTE_MS = 60_000;
const HOURS_2_MS = 7_200_000;

describe(noteServerTime, () => {
  afterEach(() => {
    resetServerClock();
  });

  it("takes the server's clock when this browser's runs ahead", () => {
    noteServerTime(new Date(LOCAL - HOURS_2_MS), LOCAL);
    const off = serverNow().getTime() - Date.now();
    expect(Math.abs(off + HOURS_2_MS)).toBeLessThan(MINUTE_MS);
  });

  it("ignores less than a minute: the server's minute is floored", () => {
    noteServerTime(new Date(LOCAL - MINUTE_MS + 1), LOCAL);
    expect(Math.abs(serverNow().getTime() - Date.now())).toBeLessThan(MINUTE_MS);
  });
});
