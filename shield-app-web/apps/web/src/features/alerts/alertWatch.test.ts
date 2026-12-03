import type { HazardEvent } from "@shield/api-client";
import { describe, expect, it, vi } from "vite-plus/test";

import type { Alert, Baseline } from "@/domain/alerts.ts";
import type { Region } from "@/domain/regions.ts";
import { DEFAULT_FILTERS, DEFAULT_PREFS } from "@/domain/regions.ts";
import { makeEvent } from "@/domain/testEvents.ts";
import type { LiveUpdate } from "@/lib/live/liveChange.ts";

import type { Loaded, WatchEnv } from "./alertWatch.ts";
import { alertWatcher } from "./alertWatch.ts";

const HOME: Region = {
  id: "home",
  name: "Home",
  area: { kind: "box", box: { west: -10, south: 37, east: -8, north: 40 } },
  filters: DEFAULT_FILTERS,
  prefs: DEFAULT_PREFS,
  createdAt: "2026-12-02T10:00:00Z",
};

function lisbon(overrides: Partial<HazardEvent> = {}): HazardEvent {
  return makeEvent({
    id: "e1",
    centroid: { latitude: 38.7, longitude: -9.1 },
    kind: "observed",
    severity: "severe",
    status: "active",
    ...overrides,
  });
}

function created(event: HazardEvent): LiveUpdate {
  return { change: { kind: "created", event }, cursor: "1" };
}

function updated(event: HazardEvent): LiveUpdate {
  return { change: { kind: "upsert", event }, cursor: "2" };
}

const HEARTBEAT: LiveUpdate = { change: undefined, cursor: undefined };
const RESET: LiveUpdate = { change: { kind: "reset" }, cursor: undefined };

const NOON = Date.parse("2026-12-02T12:00:00Z");
const MINUTE_MS = 60_000;

interface Harness {
  env: WatchEnv;
  alerts: Alert[];
  state: { baseline: Baseline; leading: boolean; ready: boolean; regions: Region[]; now: number };
  loads: { fresh: boolean }[];
  /** Ends the oldest load still waiting, with `events` (complete unless said). */
  finish: (events: readonly HazardEvent[], complete?: boolean) => void;
}

/** Loads wait until the test ends them, so a test can say what happens meanwhile. */
function harness(): Harness {
  const alerts: Alert[] = [];
  const state = { baseline: {} as Baseline, leading: true, ready: true, regions: [HOME], now: NOON };
  const loads: { fresh: boolean }[] = [];
  const waiting: ((loaded: Loaded) => void)[] = [];
  const env: WatchEnv = {
    leading: () => state.leading,
    ready: () => state.ready,
    regions: () => state.regions,
    baseline: () => state.baseline,
    setBaseline: (next) => {
      state.baseline = next;
    },
    addAlerts: (added) => {
      const known = new Set(alerts.map((each) => each.id));
      const news = added.filter((each) => !known.has(each.id));
      alerts.push(...news);
      return news;
    },
    noteMissed: vi.fn<(at: Date) => void>(),
    load: (_region, fresh) => {
      loads.push({ fresh });
      // oxlint-disable-next-line promise/avoid-new -- a load the test ends when it chooses
      return new Promise<Loaded>((resolve) => {
        waiting.push(resolve);
      });
    },
    announce: vi.fn<(alert: Alert, region: Region) => void>(),
    now: () => new Date(state.now),
  };
  const finish = (events: readonly HazardEvent[], complete = true): void => {
    waiting.shift()?.({ events, complete });
  };
  return { env, alerts, state, loads, finish };
}

/** How many times a spy ran (the lint rules on call counts contradict each other for once). */
function callCount(spy: (...args: never[]) => unknown): number {
  return vi.mocked(spy).mock.calls.length;
}

/** Lets awaited loads and the rounds after them run. */
async function settled(): Promise<void> {
  for (let tick = 0; tick < 5; tick += 1) {
    // oxlint-disable-next-line no-await-in-loop -- each tick lets the next step of the chain run
    await Promise.resolve();
  }
}

/** A watcher whose region is seeded with `events`. */
async function seededWith(
  events: readonly HazardEvent[],
): Promise<Harness & { watcher: ReturnType<typeof alertWatcher> }> {
  const made = harness();
  const watcher = alertWatcher(made.env);
  watcher.regionsChanged();
  made.finish(events);
  await settled();
  return { ...made, watcher };
}

describe(alertWatcher, () => {
  it("seeds a new region silently, then alerts what changes after", async () => {
    expect.hasAssertions();
    const { watcher, alerts, state, env } = await seededWith([lisbon()]);
    expect(state.baseline["home"]?.seeded).toBe(true);
    watcher.hear(updated(lisbon()));
    expect(alerts).toStrictEqual([]);
    watcher.hear(updated(lisbon({ severity: "extreme" })));
    expect(alerts).toMatchObject([{ reason: "raised", severity: "extreme" }]);
    expect(callCount(env.announce)).toBe(1);
  });

  it("does nothing in a tab that doesn't hold the stream", () => {
    const { env, alerts, state, loads } = harness();
    state.leading = false;
    const watcher = alertWatcher(env);
    watcher.regionsChanged();
    watcher.hear(created(lisbon()));
    expect(alerts).toStrictEqual([]);
    expect(loads).toStrictEqual([]);
  });

  it("marks what a page just opened replays before it is ready", async () => {
    expect.hasAssertions();
    const { watcher, alerts, state } = await seededWith([]);
    state.ready = false;
    watcher.hear(created(lisbon()));
    expect(alerts).toMatchObject([{ replayed: true }]);
  });

  it("takes what a short drop replays as live, and what a long one does as missed", async () => {
    expect.hasAssertions();
    const { watcher, alerts, state } = await seededWith([]);
    watcher.hear(HEARTBEAT);
    state.ready = false;
    state.now += 5 * MINUTE_MS;
    watcher.hear(created(lisbon({ id: "short" })));
    state.now += MINUTE_MS;
    watcher.hear(created(lisbon({ id: "long" })));
    expect(alerts).toMatchObject([
      { eventId: "short", replayed: false },
      { eventId: "long", replayed: true },
    ]);
  });

  it("knows how long the gap was in a tab that only now takes the stream", async () => {
    expect.hasAssertions();
    const { watcher, alerts, state } = await seededWith([]);
    state.leading = false;
    watcher.hear(HEARTBEAT);
    state.leading = true;
    state.ready = false;
    state.now += MINUTE_MS;
    watcher.hear(created(lisbon()));
    expect(alerts).toMatchObject([{ replayed: false }]);
  });

  it("after a reset, notes the gap and reseeds from a fresh load before trusting updates", async () => {
    expect.hasAssertions();
    const { watcher, env, alerts, state, loads, finish } = await seededWith([]);
    watcher.hear(RESET);
    expect(callCount(env.noteMissed)).toBe(1);
    expect(state.baseline["home"]?.seeded).toBe(false);
    expect(loads.at(-1)).toStrictEqual({ fresh: true });
    finish([lisbon({ severity: "extreme" })]);
    await settled();
    watcher.hear(updated(lisbon({ severity: "extreme" })));
    expect(alerts).toStrictEqual([]);
  });

  it("drops a load begun before a reset and seeds again, fresh", async () => {
    expect.hasAssertions();
    const { env, state, loads, finish } = harness();
    const watcher = alertWatcher(env);
    watcher.regionsChanged();
    watcher.hear(RESET);
    finish([]);
    await settled();
    expect(state.baseline["home"]?.seeded).not.toBe(true);
    expect(loads).toStrictEqual([{ fresh: false }, { fresh: true }]);
    finish([]);
    await settled();
    expect(state.baseline["home"]?.seeded).toBe(true);
  });

  it("drops a load for a region edited or deleted meanwhile, and one in a tab that lost the stream", async () => {
    expect.hasAssertions();
    const { env, state, finish } = harness();
    const watcher = alertWatcher(env);
    watcher.regionsChanged();
    state.regions = [];
    watcher.regionsChanged();
    finish([lisbon()]);
    await settled();
    expect(state.baseline).toStrictEqual({});

    state.regions = [HOME];
    watcher.regionsChanged();
    await settled();
    state.leading = false;
    finish([lisbon()]);
    await settled();
    expect(state.baseline["home"]?.seeded).not.toBe(true);
  });

  it("keeps what the stream said during a load: an event created then alerts once", async () => {
    expect.hasAssertions();
    const { env, alerts, finish } = harness();
    const watcher = alertWatcher(env);
    watcher.regionsChanged();
    watcher.hear(created(lisbon({ id: "mid" })));
    // The load predates the event.
    finish([]);
    await settled();
    watcher.hear(updated(lisbon({ id: "mid" })));
    expect(alerts.map((each) => each.eventId)).toStrictEqual(["mid"]);
  });

  it("starts a region again when its area or filters change", async () => {
    expect.hasAssertions();
    const { watcher, state, loads } = await seededWith([lisbon()]);
    state.regions = [{ ...HOME, filters: { ...HOME.filters, minimumSeverity: "minor" } }];
    watcher.regionsChanged();
    expect(state.baseline["home"]?.seeded).toBe(false);
    expect(loads).toHaveLength(2);
  });

  it("forgets an event removed by its source or no longer active", async () => {
    expect.hasAssertions();
    const { watcher, state } = await seededWith([lisbon(), lisbon({ id: "e2" })]);
    watcher.hear({ change: { kind: "removed", id: "e1" }, cursor: "4" });
    watcher.hear(updated(lisbon({ id: "e2", status: "resolved" })));
    expect(state.baseline["home"]?.events).toStrictEqual({});
  });

  it("announces only alerts it didn't have, and a browser that refuses never stops it", async () => {
    expect.hasAssertions();
    const { watcher, env, alerts } = await seededWith([]);
    vi.mocked(env.announce).mockImplementation(() => {
      throw new TypeError("Illegal constructor");
    });
    watcher.hear(created(lisbon()));
    env.setBaseline({ home: { seeded: true, events: {} } });
    watcher.hear(created(lisbon()));
    expect(alerts).toHaveLength(1);
    expect(callCount(env.announce)).toBe(1);
  });

  it("leaves a region seeded from a cut-short load to new events only", async () => {
    expect.hasAssertions();
    const { env, alerts, finish } = harness();
    const watcher = alertWatcher(env);
    watcher.regionsChanged();
    finish([], false);
    await settled();
    watcher.hear(updated(lisbon({ id: "left out" })));
    watcher.hear(created(lisbon({ id: "brand new" })));
    expect(alerts.map((each) => each.eventId)).toStrictEqual(["brand new"]);
  });
});
