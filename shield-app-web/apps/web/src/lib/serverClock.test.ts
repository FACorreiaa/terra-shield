import { afterEach, describe, expect, it } from "vite-plus/test";

import { noteServerAgrees, noteServerTime, resetServerClock, serverNow } from "./serverClock.ts";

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

describe(noteServerAgrees, () => {
  afterEach(() => {
    resetServerClock();
  });

  it("forgets the skew once a fresh answer agrees with this clock again", () => {
    expect.hasAssertions();
    noteServerTime(new Date(LOCAL - HOURS_2_MS), LOCAL);
    noteServerAgrees(new Date(LOCAL + 2000), LOCAL);
    expect(Math.abs(serverNow().getTime() - Date.now())).toBeLessThan(MINUTE_MS);
  });

  it("never takes a skew from an answer: a cached one carries an old Date", () => {
    expect.hasAssertions();
    noteServerTime(new Date(LOCAL - HOURS_2_MS), LOCAL);
    noteServerAgrees(new Date(LOCAL - 2 * MINUTE_MS), LOCAL);
    noteServerAgrees(undefined, LOCAL);
    const off = serverNow().getTime() - Date.now();
    expect(Math.abs(off + HOURS_2_MS)).toBeLessThan(MINUTE_MS);
  });
});
