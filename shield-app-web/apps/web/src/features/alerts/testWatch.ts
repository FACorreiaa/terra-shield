import type { HazardEvent } from "@shield/api-client";
import { vi } from "vite-plus/test";

import type { Alert, Baseline } from "@/domain/alerts.ts";
import type { Region } from "@/domain/regions.ts";
import { DEFAULT_FILTERS, DEFAULT_PREFS } from "@/domain/regions.ts";
import { makeEvent } from "@/domain/testEvents.ts";
import type { LiveUpdate } from "@/lib/live/liveChange.ts";

import type { Loaded, WatchEnv } from "./alertWatch.ts";
import { alertWatcher } from "./alertWatch.ts";

/** Test support for the alert watcher: one saved region around Lisbon, and an environment a test drives. */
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
const READY: LiveUpdate = { change: { kind: "ready" }, cursor: undefined };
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

/** More than the steps of one load and the round after it. */
const TICKS = 5;

/** Lets awaited loads and the rounds after them run. */
async function settled(): Promise<void> {
  for (let tick = 0; tick < TICKS; tick += 1) {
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

export { callCount, created, harness, HEARTBEAT, HOME, lisbon, MINUTE_MS, READY, RESET, seededWith, settled, updated };
