import { describe, expect, it } from "vite-plus/test";

import { clock, day, isStale, label, relative, resolvedWords, stamp, utcDay } from "./freshness.ts";
import { AT, SAMPLE_NOW, sampleEvent } from "./testEvents.ts";

const now = SAMPLE_NOW;
const ago = (seconds: number, from: Date = now): Date => new Date(from.getTime() - seconds * 1000);

describe(relative, () => {
  it.each([
    [5, "now"],
    [45, "45 s ago"],
    [12 * 60, "12 min ago"],
    [3 * 3600, "3 h ago"],
    [2 * 86_400, "2 d ago"],
    [-23, "now"],
    [-60, "in 1 min"],
    [-600, "in 10 min"],
  ])("reads %i s as %s", (seconds, expected) => {
    expect(relative(ago(seconds), now)).toBe(expected);
  });
});

describe(isStale, () => {
  it("turns stale after three poll intervals", () => {
    expect(isStale(ago(179), 60, now)).toBe(false);
    expect(isStale(ago(181), 60, now)).toBe(true);
  });
});

// The suite runs at America/St_Johns (vite.config.ts): half an hour off, with summer time, so a
// local reading can never pass by being UTC.
describe(clock, () => {
  it("formats hours and minutes in UTC, with the suffix", () => {
    expect(clock(now, "utc")).toBe("08:00 UTC");
  });

  it("formats the device's own time without a suffix, half-hour offsets and summer time included", () => {
    expect(clock(now, "local")).toBe("04:30");
    expect(clock(new Date("2026-07-01T12:00:00Z"), "local")).toBe("09:30");
  });
});

describe(day, () => {
  it("names the day the chosen clock is on", () => {
    const lateUtc = new Date("2026-11-16T02:00:00Z");
    expect(day(lateUtc, "utc")).toBe("16 Nov");
    expect(day(lateUtc, "local")).toBe("15 Nov");
  });
});

describe(label, () => {
  it("pairs the relative time with the clock", () => {
    expect(label(ago(720, AT), "utc", AT)).toBe("12 min ago · 14:08 UTC");
    expect(label(ago(720, AT), "local", AT)).toBe("12 min ago · 10:38");
  });
});

describe(utcDay, () => {
  it("names the day and month in UTC whatever the device's zone, September as Sep", () => {
    expect(utcDay(new Date("2026-09-10T00:00:00Z"))).toBe("10 Sep");
    expect(utcDay(new Date("2026-08-09T23:59:00Z"))).toBe("9 Aug");
  });
});

describe(stamp, () => {
  it.each([
    [720, "12 min ago · 14:08 UTC"],
    [3 * 86_400, "3 d ago · 13 Nov, 14:20 UTC"],
    [-2 * 86_400, "in 2 d · 18 Nov, 14:20 UTC"],
  ])("reads %i s ago as %s", (seconds, expected) => {
    expect(stamp(ago(seconds, AT), "utc", AT)).toBe(expected);
  });

  it("puts the date on the local clock too", () => {
    expect(stamp(ago(3 * 86_400, AT), "local", AT)).toBe("3 d ago · 13 Nov, 10:50");
  });
});

describe(resolvedWords, () => {
  const resolved = sampleEvent(-1);

  it("prefers an end time that has passed", () => {
    expect(resolvedWords(resolved, now)).toBe("Resolved · ended 50 min ago");
  });

  it("falls back to the last update without an end or with one still ahead", () => {
    const { endedAt: _ended, ...noEnd } = resolved;
    expect(resolvedWords(noEnd, now)).toBe("Resolved · updated 50 min ago");
    const futureEnd = { ...resolved, endedAt: new Date(now.getTime() + 3_600_000).toISOString() };
    expect(resolvedWords(futureEnd, now)).toBe("Resolved · updated 50 min ago");
  });

  it("says nothing for an active event", () => {
    expect(resolvedWords(sampleEvent(0), now)).toBeUndefined();
  });
});
