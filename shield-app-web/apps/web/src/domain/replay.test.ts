import type { EventKind } from "@shield/api-client";
import { describe, expect, it } from "vite-plus/test";

import type { EventQuery } from "./filters.ts";
import { activeFilters, DEFAULT_QUERY } from "./filters.ts";
import type { ReplayRange } from "./replay.ts";
import {
  clamped,
  current,
  frameAt,
  inReplay,
  REPLAY_RANGES,
  recordBegins,
  replayStatus,
  resetInReplay,
  replayTime,
  serverMinute,
  startReplay,
  toReplayQuery,
  withRange,
} from "./replay.ts";

const NOW = new Date("2026-12-03T14:37:20Z");
const DAY_MS = 86_400_000;
const HOUR_MS = 3_600_000;

function range(id: ReplayRange["id"]): ReplayRange {
  const found = REPLAY_RANGES.find((each) => each.id === id);
  if (found === undefined) {
    throw new Error(`No range ${id}`);
  }
  return found;
}

describe("replay frames", () => {
  it("opens on 7 days at the newest whole hour", () => {
    const start = startReplay(NOW);
    expect(start.range.label).toBe("7 d");
    expect(frameAt(start).toISOString()).toBe("2026-12-03T14:00:00.000Z");
    expect(frameAt({ ...start, position: 0 }).toISOString()).toBe("2026-11-26T14:00:00.000Z");
  });

  it("keeps its time across ranges, to the nearest frame", () => {
    const yesterday = { ...startReplay(NOW), position: 168 - 20 };
    expect(frameAt(yesterday).toISOString()).toBe("2026-12-02T18:00:00.000Z");
    const day = withRange(yesterday, range("day"), NOW);
    expect(frameAt(day).toISOString()).toBe("2026-12-02T18:00:00.000Z");
    const quarter = withRange(day, range("quarter"), NOW);
    expect(frameAt(quarter).toISOString()).toBe("2026-12-02T18:00:00.000Z");
  });

  it("goes to a shorter range's oldest frame when the time is further back", () => {
    const old = { ...startReplay(NOW), position: 0 };
    expect(withRange(old, range("day"), NOW).position).toBe(0);
  });

  it("never asks past the server's 90 days, even with the bar open for hours", () => {
    const oldest = frameAt({ ...withRange(startReplay(NOW), range("quarter"), NOW), position: 0 });
    const sixHoursOn = NOW.getTime() + DAY_MS / 4;
    expect(sixHoursOn - oldest.getTime()).toBeLessThan(90 * DAY_MS);
  });

  it("keeps positions in the range", () => {
    expect([clamped(range("day"), -1), clamped(range("day"), 145), clamped(range("day"), 3)]).toStrictEqual([
      0, 144, 3,
    ]);
  });
});

describe(toReplayQuery, () => {
  it("leaves out status and since, which replay refuses or ignores, and keeps the rest", () => {
    const query = { ...DEFAULT_QUERY, includeResolved: true, minimumSeverity: "severe" as const };
    expect(toReplayQuery(query)).toStrictEqual({ severity: "extreme,severe", kind: "forecast,observed,warning" });
  });

  it("counts only the filters that apply then", () => {
    const live = { ...DEFAULT_QUERY, includeResolved: true, windowSeconds: 3600, minimumSeverity: "severe" } as const;
    expect(activeFilters(live)).toStrictEqual(["severity", "window", "status"]);
    expect(activeFilters(inReplay(live))).toStrictEqual(["severity"]);
  });
});

describe(current, () => {
  it("moves the grid to end now, keeping the time", () => {
    const held = { ...startReplay(NOW), position: 160 };
    const later = new Date(NOW.getTime() + 5 * HOUR_MS);
    expect(current(held, NOW)).toBe(held);
    const moved = current(held, later);
    expect(frameAt(moved)).toStrictEqual(frameAt(held));
    expect(moved.position).toBe(155);
    expect(frameAt({ ...moved, position: moved.range.steps }).getTime()).toBe(Date.parse("2026-12-03T19:00:00Z"));
  });
});

describe(resetInReplay, () => {
  it("puts back only what replay applies", () => {
    const query: EventQuery = {
      ...DEFAULT_QUERY,
      minimumSeverity: "severe",
      kinds: new Set<EventKind>(["warning"]),
      includeResolved: true,
      windowSeconds: 3600,
      country: "CL",
    };
    expect(resetInReplay(query)).toStrictEqual({
      ...DEFAULT_QUERY,
      includeResolved: true,
      windowSeconds: 3600,
      country: "CL",
    });
  });
});

describe(recordBegins, () => {
  const since = "2026-12-13T09:20:00Z";

  it("is the record's first minute, for a frame before it", () => {
    expect(recordBegins("2026-12-13T09:19:00Z", since)?.toISOString()).toBe("2026-12-13T09:20:00.000Z");
  });

  it("is nothing from that minute on, while live, or once the record covers 90 days", () => {
    const answers = [recordBegins(since, since), recordBegins(undefined, since), recordBegins(since, undefined)];
    expect(answers).toStrictEqual([undefined, undefined, undefined]);
  });
});

describe(replayStatus, () => {
  it("is dated by what the map shows, in warning and never live", () => {
    expect(replayStatus({ asOf: "2026-12-01T14:00:00Z", loading: true, offline: false, zone: "utc" })).toStrictEqual({
      text: "Replay · 1 Dec, 14:00 UTC",
      dot: "warning",
      warns: true,
      retry: false,
      live: false,
    });
  });

  it("says when nothing has loaded, and when offline", () => {
    const words = [
      replayStatus({ asOf: undefined, loading: true, offline: false, zone: "utc" }),
      replayStatus({ asOf: undefined, loading: false, offline: false, zone: "utc" }),
      replayStatus({ asOf: undefined, loading: false, offline: true, zone: "utc" }),
      replayStatus({ asOf: "2026-12-01T14:00:00Z", loading: false, offline: true, zone: "utc" }),
    ].map(({ text }) => text);
    expect(words).toStrictEqual(["Loading replay…", "Replay · no data yet", "Offline", "Offline · 1 Dec, 14:00 UTC"]);
  });

  it("reads the server's clock to the minute", () => {
    expect(serverMinute("Thu, 03 Dec 2026 14:37:20 GMT")?.toISOString()).toBe("2026-12-03T14:37:00.000Z");
    // oxlint-disable-next-line unicorn/no-null -- what `Headers.get` answers for a missing header
    expect([serverMinute(null), serverMinute("soon")]).toStrictEqual([undefined, undefined]);
    expect(replayTime(new Date("2026-12-03T14:37:00Z"), "utc")).toBe("3 Dec, 14:37 UTC");
  });
});
