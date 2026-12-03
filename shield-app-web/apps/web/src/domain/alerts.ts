/**
 * Alerts for saved regions (DESIGN.md §10.5, built browser-local ahead of the Phase 3 gate, owner
 * 2026-11-19). The stream sends an event's current state, never what changed, so each region keeps a
 * baseline: per event, the highest severity already seen and whether it was a warning yet. A change
 * alerts only when it goes past that baseline, so a replay, a reload or a second tab never repeats
 * one. A region's baseline is seeded silently from its first load, and again after the stream resets.
 */
import type { EventKind, HazardEvent, Severity } from "@shield/api-client";

import type { Region, RegionPrefs } from "./regions.ts";
import { inRegion } from "./regions.ts";
import { isAtLeast, severityRank } from "./taxonomy.ts";

/** Why a row exists: new to the region, raised past what was seen, or now an official warning. */
type AlertReason = "new" | "raised" | "warning";

/** One alert, with the event as it was then, so the row reads without the event (which may be gone). */
interface Alert {
  /** `{regionId}:{eventId}:{severity}:{kind}`: the same step never alerts twice. */
  id: string;
  eventId: string;
  regionId: string;
  regionName: string;
  title: string;
  severity: Severity;
  sourceSeverity: string | undefined;
  kind: EventKind;
  source: string;
  /** CAP urgency and certainty, only as the source gave them (MeteoAlarm, NWS); never invented. */
  urgency: string | undefined;
  certainty: string | undefined;
  reason: AlertReason;
  /** When this tab heard it, ISO 8601; for a replayed change, when the source last updated it. */
  at: string;
  read: boolean;
  /** Heard while the stream caught up after a real absence, not a short drop: "While you were away". */
  replayed: boolean;
}

/** What a region has already seen of one event. */
interface Seen {
  severity: Severity;
  warning: boolean;
}

interface RegionBaseline {
  /** False until the region's first load (or the one after a reset) seeds it. */
  seeded: boolean;
  /** The region's area and filters it was seeded for (`regionKey`); another key means another set of events. */
  key?: string;
  events: Readonly<Record<string, Seen>>;
}

/** A load of a region's events, to seed its baseline from. */
interface Seed {
  events: readonly HazardEvent[];
  /** False when the server cut the answer short: events left out would alert as new. */
  complete: boolean;
  /** Events the stream spoke of while the load was under way: what it said of them stays. */
  heard: ReadonlySet<string>;
}

type Baseline = Readonly<Record<string, RegionBaseline>>;

/** One change from the stream, as this tab heard it. */
interface Heard {
  /** `created` is a new event; anything else is the event's latest state. */
  created: boolean;
  event: HazardEvent;
  /** The stream is replaying what was missed in a real absence (a short drop's replay counts as live). */
  replayed: boolean;
  now: Date;
}

const EMPTY: RegionBaseline = { seeded: false, events: {} };

function attrText(event: HazardEvent, key: string): string | undefined {
  const value: unknown = event.attrs?.[key];
  return typeof value === "string" && value.trim() !== "" ? value : undefined;
}

/** Through the region's alert preferences: minimum severity and kinds, active only. */
function passesPrefs(prefs: Pick<RegionPrefs, "minimumSeverity" | "kinds">, event: HazardEvent): boolean {
  return (
    event.status === "active" && isAtLeast(event.severity, prefs.minimumSeverity) && prefs.kinds.includes(event.kind)
  );
}

/** The step this state is past the baseline, if any; a region not seeded yet trusts only `created`. */
function reasonFor(heard: Heard, before: Seen | undefined, seeded: boolean): AlertReason | undefined {
  const { event } = heard;
  if (before === undefined) {
    return heard.created || seeded ? "new" : undefined;
  }
  if (severityRank(event.severity) > severityRank(before.severity)) {
    return "raised";
  }
  return event.kind === "warning" && !before.warning ? "warning" : undefined;
}

/** The baseline after seeing `event`: never lower than before. */
function seenAfter(before: Seen | undefined, event: HazardEvent): Seen {
  const warning = event.kind === "warning" || (before?.warning ?? false);
  if (before !== undefined && severityRank(before.severity) >= severityRank(event.severity)) {
    return { severity: before.severity, warning };
  }
  return { severity: event.severity, warning };
}

function alertOf(region: Region, reason: AlertReason, { event, now, replayed }: Heard): Alert {
  return {
    id: `${region.id}:${event.id}:${event.severity}:${event.kind}`,
    eventId: event.id,
    regionId: region.id,
    regionName: region.name,
    title: event.title,
    severity: event.severity,
    sourceSeverity: event.sourceSeverity ?? undefined,
    kind: event.kind,
    source: event.source,
    urgency: attrText(event, "urgency"),
    certainty: attrText(event, "certainty"),
    reason,
    at: replayed ? event.updatedAt : now.toISOString(),
    read: false,
    replayed,
  };
}

/** One region's part: its alert, if the change earns one, and its baseline after. */
function forRegion(
  region: Region,
  current: RegionBaseline,
  heard: Heard,
): { alert: Alert | undefined; next: RegionBaseline } {
  const { event } = heard;
  const before = current.events[event.id];
  const reason = reasonFor(heard, before, current.seeded);
  const next = { ...current, events: { ...current.events, [event.id]: seenAfter(before, event) } };
  const alerts = reason !== undefined && passesPrefs(region.prefs, event);
  return { alert: alerts ? alertOf(region, reason, heard) : undefined, next };
}

/** The alerts one stream change earns across the saved regions, and the baseline after it (the same object if untouched). */
function deriveAlerts(
  regions: readonly Region[],
  baseline: Baseline,
  heard: Heard,
): { alerts: Alert[]; baseline: Baseline } {
  const alerts: Alert[] = [];
  const touched: Record<string, RegionBaseline> = {};
  for (const region of regions) {
    if (inRegion(region, heard.event)) {
      const { alert, next: after } = forRegion(region, baseline[region.id] ?? EMPTY, heard);
      touched[region.id] = after;
      if (alert !== undefined) {
        alerts.push(alert);
      }
    }
  }
  // The same object when no region holds the event: nothing to write.
  return { alerts, baseline: Object.keys(touched).length === 0 ? baseline : { ...baseline, ...touched } };
}

/** What a region's baseline depends on: the events in it, by its area and filters (not its alert preferences). */
function regionKey(region: Pick<Region, "area" | "filters">): string {
  return JSON.stringify([region.area, region.filters]);
}

/**
 * A region's baseline from a load of its events: everything there now counts as seen, silently.
 * What the stream said during the load is kept (the load may predate it); anything else not in the
 * load is forgotten, so the baseline holds what the region has now. A cut-short load leaves the
 * region unseeded: only new events alert until a full one.
 */
function seedRegion(baseline: Baseline, region: Pick<Region, "id" | "area" | "filters">, seed: Seed): Baseline {
  const current = baseline[region.id]?.events ?? {};
  const seen: Record<string, Seen> = {};
  for (const [id, was] of Object.entries(current)) {
    if (seed.heard.has(id)) {
      seen[id] = was;
    }
  }
  for (const event of seed.events) {
    seen[event.id] = seenAfter(current[event.id], event);
  }
  return { ...baseline, [region.id]: { seeded: seed.complete, key: regionKey(region), events: seen } };
}

/** After a stream reset every region waits for a fresh load before trusting updates again. */
function unseedAll(baseline: Baseline): Baseline {
  return Object.fromEntries(Object.entries(baseline).map(([id, region]) => [id, { ...region, seeded: false }]));
}

/**
 * Only the saved regions' baselines: a deleted region's goes with it, and one whose area or filters
 * changed starts again, unseeded, since the events in it are another set.
 */
function matchRegions(baseline: Baseline, regions: readonly Pick<Region, "id" | "area" | "filters">[]): Baseline {
  const next: Record<string, RegionBaseline> = {};
  let changed = false;
  for (const region of regions) {
    const kept = baseline[region.id];
    if (kept !== undefined) {
      const same = kept.key === regionKey(region);
      next[region.id] = same ? kept : { seeded: false, events: {} };
      changed ||= !same;
    }
  }
  changed ||= Object.keys(next).length !== Object.keys(baseline).length;
  return changed ? next : baseline;
}

/** Forgets an event everywhere: removed by its source, or no longer active (the same object if no region had it). */
function forgetEvent(baseline: Baseline, eventId: string): Baseline {
  if (!Object.values(baseline).some((region) => eventId in region.events)) {
    return baseline;
  }
  return Object.fromEntries(
    Object.entries(baseline).map(([id, region]) => {
      const { [eventId]: _gone, ...events } = region.events;
      return [id, { ...region, events }];
    }),
  );
}

const MINUTES_PER_HOUR = 60;
const CLOCK = /^(?<hours>[01]\d|2[0-3]):(?<minutes>[0-5]\d)$/u;

/** Minutes after local midnight for "HH:MM"; undefined when it isn't one. */
function minutesOf(clock: string): number | undefined {
  const groups = CLOCK.exec(clock)?.groups;
  return groups === undefined ? undefined : Number(groups["hours"]) * MINUTES_PER_HOUR + Number(groups["minutes"]);
}

/** Whether `now` (local time) falls in the quiet hours; a span past midnight wraps. */
function inQuietHours(quiet: RegionPrefs["quietHours"], now: Date): boolean {
  const from = quiet === undefined ? undefined : minutesOf(quiet.from);
  const to = quiet === undefined ? undefined : minutesOf(quiet.to);
  if (from === undefined || to === undefined || from === to) {
    return false;
  }
  const at = now.getHours() * MINUTES_PER_HOUR + now.getMinutes();
  return from < to ? at >= from && at < to : at >= from || at < to;
}

/** Whether the browser should show this alert now: the region notifies, and it's not quiet (or extreme gets through). */
function shouldNotify(prefs: RegionPrefs, alert: Pick<Alert, "severity" | "replayed">, now: Date): boolean {
  if (!prefs.notify || alert.replayed) {
    return false;
  }
  return !inQuietHours(prefs.quietHours, now) || (alert.severity === "extreme" && prefs.extremeBypass);
}

export type { Alert, AlertReason, Baseline, Heard, RegionBaseline, Seed, Seen };
export {
  deriveAlerts,
  forgetEvent,
  inQuietHours,
  matchRegions,
  minutesOf,
  regionKey,
  seedRegion,
  shouldNotify,
  unseedAll,
};
