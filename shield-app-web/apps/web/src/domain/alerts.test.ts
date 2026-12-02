import type { HazardEvent } from "@shield/api-client";
import { describe, expect, it } from "vite-plus/test";

import type { Alert, Baseline, Seed } from "./alerts.ts";
import {
  deriveAlerts,
  forgetEvent,
  inQuietHours,
  matchRegions,
  seedRegion,
  shouldNotify,
  unseedAll,
} from "./alerts.ts";
import type { Region } from "./regions.ts";
import { DEFAULT_FILTERS, DEFAULT_PREFS } from "./regions.ts";
import { makeEvent } from "./testEvents.ts";

const HOME: Region = {
  id: "home",
  name: "Home",
  area: { kind: "box", box: { west: -10, south: 37, east: -8, north: 40 } },
  filters: DEFAULT_FILTERS,
  prefs: DEFAULT_PREFS,
  createdAt: "2026-12-02T10:00:00Z",
};

const NOW = new Date("2026-12-02T12:00:00Z");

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

interface Options {
  created?: boolean;
  replayed?: boolean;
}

/** What one change earns for Home, and the baseline after it. */
function hear(baseline: Baseline, event: HazardEvent, options: Options = {}): { alerts: Alert[]; baseline: Baseline } {
  return deriveAlerts([HOME], baseline, {
    created: options.created ?? false,
    replayed: options.replayed ?? false,
    event,
    now: NOW,
  });
}

/** Only the alerts. */
function alertsFor(baseline: Baseline, event: HazardEvent, options: Options = {}): Alert[] {
  return hear(baseline, event, options).alerts;
}

/** A complete load of `events`, nothing heard while it ran. */
function full(events: readonly HazardEvent[]): Seed {
  return { events, complete: true, heard: new Set() };
}

const SEEDED: Baseline = seedRegion({}, HOME, full([]));
const NEW = { created: true };

describe(deriveAlerts, () => {
  it("alerts a new severe event in the region, once", () => {
    const first = hear(SEEDED, lisbon(), NEW);
    expect(first.alerts).toMatchObject([{ eventId: "e1", regionId: "home", reason: "new", read: false }]);
    // The same state again (a replay, another tab's echo) is nothing new.
    expect(alertsFor(first.baseline, lisbon())).toStrictEqual([]);
  });

  it("alerts a raise past what was seen, and nothing at or below it", () => {
    const moderate = lisbon({ severity: "moderate" });
    const extreme = lisbon({ severity: "extreme" });
    const seeded = seedRegion({}, HOME, full([moderate]));
    expect(alertsFor(seeded, moderate)).toStrictEqual([]);
    const raised = hear(seeded, extreme);
    expect(raised.alerts).toMatchObject([{ reason: "raised", severity: "extreme" }]);
    // Lowered, then raised back to the highest seen: still nothing new.
    const lowered = hear(raised.baseline, lisbon()).baseline;
    expect(alertsFor(lowered, extreme)).toStrictEqual([]);
  });

  it("alerts an observed event that becomes an official warning", () => {
    const seeded = seedRegion({}, HOME, full([lisbon()]));
    expect(alertsFor(seeded, lisbon({ kind: "warning" }))).toMatchObject([{ reason: "warning", kind: "warning" }]);
  });

  it("stays quiet below the region's minimum severity, but remembers it", () => {
    const moderate = hear(SEEDED, lisbon({ severity: "moderate" }), NEW);
    expect(moderate.alerts).toStrictEqual([]);
    expect(moderate.baseline[HOME.id]?.events["e1"]?.severity).toBe("moderate");
  });

  it("before its first load a region trusts only new events: an update may be old news", () => {
    expect(alertsFor({}, lisbon())).toStrictEqual([]);
    expect(alertsFor({}, lisbon(), NEW)).toHaveLength(1);
  });

  it("leaves the baseline as it was for an event in no region", () => {
    expect(hear(SEEDED, lisbon({ centroid: { latitude: 51.5, longitude: -0.1 } })).baseline).toBe(SEEDED);
  });

  it("ignores events outside the region, and resolved ones", () => {
    expect(alertsFor(SEEDED, lisbon({ centroid: { latitude: 51.5, longitude: -0.1 } }), NEW)).toStrictEqual([]);
    expect(alertsFor(SEEDED, lisbon({ status: "resolved" }), NEW)).toStrictEqual([]);
  });

  it("marks what the stream replays after a gap", () => {
    expect(alertsFor(SEEDED, lisbon(), { created: true, replayed: true })).toMatchObject([{ replayed: true }]);
  });

  it("takes urgency and certainty only from the source's own fields", () => {
    const cap = lisbon({ kind: "warning", attrs: { urgency: "Immediate", certainty: "Likely" } });
    expect(alertsFor(SEEDED, cap, NEW)).toMatchObject([{ urgency: "Immediate", certainty: "Likely" }]);
    expect(alertsFor(SEEDED, lisbon(), NEW)).toMatchObject([{ urgency: undefined, certainty: undefined }]);
  });
});

describe(unseedAll, () => {
  it("after a reset, updates wait for a fresh load; the load seeds silently", () => {
    const moderate = lisbon({ severity: "moderate" });
    const reset = unseedAll(seedRegion({}, HOME, full([moderate])));
    expect(alertsFor(reset, lisbon({ id: "e2" }))).toStrictEqual([]);
    const extreme = lisbon({ severity: "extreme" });
    const reloaded = seedRegion(reset, HOME, full([extreme]));
    expect(alertsFor(reloaded, extreme)).toStrictEqual([]);
  });
});

describe(seedRegion, () => {
  it("keeps what the stream said during the load, and forgets what neither mentions", () => {
    const before = seedRegion({}, HOME, full([lisbon({ id: "old" }), lisbon({ id: "gone" })]));
    const during = hear(before, lisbon({ id: "mid", severity: "extreme" }), NEW).baseline;
    const after = seedRegion(during, HOME, {
      events: [lisbon({ id: "old" })],
      complete: true,
      heard: new Set(["mid"]),
    });
    expect(after[HOME.id]?.events).toStrictEqual({
      mid: { severity: "extreme", warning: false },
      old: { severity: "severe", warning: false },
    });
    expect(alertsFor(after, lisbon({ id: "mid", severity: "extreme" }))).toStrictEqual([]);
  });

  it("leaves a region unseeded after a cut-short load: only new events alert", () => {
    const short = seedRegion({}, HOME, { events: [], complete: false, heard: new Set() });
    expect(alertsFor(short, lisbon({ id: "left out" }))).toStrictEqual([]);
    expect(alertsFor(short, lisbon({ id: "brand new" }), NEW)).toHaveLength(1);
  });
});

describe(matchRegions, () => {
  it("drops a deleted region's baseline and keeps an unchanged one as it is", () => {
    const kept = matchRegions({ ...SEEDED, gone: { seeded: true, events: {} } }, [HOME]);
    expect(Object.keys(kept)).toStrictEqual([HOME.id]);
    expect(matchRegions(SEEDED, [HOME])).toBe(SEEDED);
  });

  it("starts a region again when its area or filters change", () => {
    const seeded = seedRegion({}, HOME, full([lisbon()]));
    const wider = { ...HOME, filters: { ...HOME.filters, minimumSeverity: "minor" as const } };
    expect(matchRegions(seeded, [wider])[HOME.id]).toStrictEqual({ seeded: false, events: {} });
  });
});

describe(forgetEvent, () => {
  it("forgets an event in every region, and returns the same baseline when none had it", () => {
    const seeded = seedRegion({}, HOME, full([lisbon()]));
    expect(forgetEvent(seeded, "e1")[HOME.id]?.events).toStrictEqual({});
    expect(forgetEvent(seeded, "other")).toBe(seeded);
  });
});

function local(hours: number, minutes = 0): Date {
  return new Date(2026, 11, 2, hours, minutes);
}

describe(inQuietHours, () => {
  it("wraps past midnight", () => {
    const night = { from: "22:00", to: "07:00" };
    expect(inQuietHours(night, local(23))).toBe(true);
    expect(inQuietHours(night, local(6, 59))).toBe(true);
    expect(inQuietHours(night, local(7))).toBe(false);
    expect(inQuietHours(night, local(12))).toBe(false);
  });

  it("is never quiet without hours, or with nonsense", () => {
    expect(inQuietHours(undefined, local(23))).toBe(false);
    expect(inQuietHours({ from: "25:00", to: "07:00" }, local(23))).toBe(false);
  });
});

describe(shouldNotify, () => {
  const night = local(23);
  const quiet = { ...DEFAULT_PREFS, notify: true, quietHours: { from: "22:00", to: "07:00" } };
  const bypass = { ...quiet, extremeBypass: true };
  const extreme = { severity: "extreme", replayed: false } as const;

  it("keeps quiet hours unless the region lets extreme through", () => {
    expect(shouldNotify(quiet, extreme, night)).toBe(false);
    expect(shouldNotify(bypass, extreme, night)).toBe(true);
    expect(shouldNotify(bypass, { severity: "severe", replayed: false }, night)).toBe(false);
  });

  it("never for a region that doesn't notify, or for what was missed", () => {
    expect(shouldNotify(DEFAULT_PREFS, extreme, NOW)).toBe(false);
    expect(shouldNotify({ ...DEFAULT_PREFS, notify: true }, { ...extreme, replayed: true }, NOW)).toBe(false);
  });
});
