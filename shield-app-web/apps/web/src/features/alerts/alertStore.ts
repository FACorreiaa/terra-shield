import { SEVERITY_ORDER } from "@shield/api-client";
import type { Severity } from "@shield/api-client";
import { useSyncExternalStore } from "react";
import { z } from "zod";

import type { Alert, Baseline, RegionBaseline, Seen } from "@/domain/alerts.ts";
import type { Unsubscribe } from "@/lib/storage.ts";
import { readStored, removeStored, subscribeStored, writeStored } from "@/lib/storage.ts";

/**
 * The alert center's rows (`shield.alerts` v1, newest first, at most 500) and the baseline they
 * are judged against (`shield.alertBaseline` v1), kept in this browser and shared between its tabs.
 * The tab holding the stream adds alerts; any tab marks them read. Each write starts from what is
 * stored now, not this tab's copy, so two tabs writing close together never undo each other.
 */
const ALERTS_KEY = "shield.alerts";
const BASELINE_KEY = "shield.alertBaseline";
const VERSION = 1;
const MAX_ALERTS = 500;
/** A seen event stored compactly: its severity, with "!" once it has been a warning. */
const WARNED = "!";

const severity = z.enum(SEVERITY_ORDER);
const text = z.string().optional();
const alertSchema = z.object({
  id: z.string().min(1),
  eventId: z.string().min(1),
  regionId: z.string().min(1),
  regionName: z.string(),
  title: z.string(),
  severity,
  sourceSeverity: text,
  kind: z.enum(["observed", "warning", "forecast"]),
  source: z.string(),
  urgency: text,
  certainty: text,
  reason: z.enum(["new", "raised", "warning"]),
  at: z.string().refine((value) => !Number.isNaN(Date.parse(value))),
  read: z.boolean(),
  replayed: z.boolean(),
});
/** Each row is read on its own: one this version can't read is skipped, not the whole center. */
const alertsSchema = z.object({
  alerts: z.array(z.unknown()),
  /** When the stream last lost changes it couldn't replay (a reset). */
  missedAt: z.string().optional(),
});
const seenEvents = z.record(z.string(), z.string());
const regionBaseline = z.object({ seeded: z.boolean(), key: z.string().optional(), events: seenEvents });
const baselineSchema = z.record(z.string(), regionBaseline);

interface AlertState {
  alerts: readonly Alert[];
  missedAt: string | undefined;
}

const EMPTY: AlertState = { alerts: [], missedAt: undefined };
const listeners = new Set<() => void>();
const cache: { state: AlertState | undefined } = { state: undefined };

function read(): AlertState {
  const stored = readStored(ALERTS_KEY, VERSION, alertsSchema, { alerts: [] });
  const alerts: Alert[] = [];
  for (const row of stored.alerts) {
    const parsed = alertSchema.safeParse(row);
    if (parsed.success) {
      // Optional when stored, always present (maybe undefined) on an alert.
      const { sourceSeverity, urgency, certainty } = parsed.data;
      alerts.push({ ...parsed.data, sourceSeverity, urgency, certainty });
    }
  }
  return { alerts, missedAt: stored.missedAt };
}

function alertState(): AlertState {
  cache.state ??= read();
  return cache.state;
}

/** What is stored now: another tab may have written since this one last read. */
function fresh(): AlertState {
  cache.state = read();
  return cache.state;
}

function notify(): void {
  for (const listener of listeners) {
    listener();
  }
}

function saveState(next: AlertState): void {
  cache.state = next;
  writeStored(ALERTS_KEY, VERSION, next);
  notify();
}

function keptOverCap(alert: Alert): boolean {
  return alert.severity === "extreme" && !alert.read;
}

/**
 * At most 500, newest first. Over that the oldest go first, read and lesser ones before an unread
 * extreme alert, which is never dismissed in bulk (DESIGN.md §10.5).
 */
function capped(alerts: readonly Alert[]): Alert[] {
  let over = alerts.length - MAX_ALERTS;
  if (over <= 0) {
    return [...alerts];
  }
  const kept: Alert[] = [];
  for (let index = alerts.length - 1; index >= 0; index -= 1) {
    const alert = alerts[index];
    if (alert !== undefined) {
      if (over > 0 && !keptOverCap(alert)) {
        over -= 1;
      } else {
        kept.push(alert);
      }
    }
  }
  return kept.toReversed().slice(0, MAX_ALERTS);
}

/** Adds new alerts in front and returns those it didn't have; an id already there is kept as it is. */
function addAlerts(added: readonly Alert[]): readonly Alert[] {
  if (added.length === 0) {
    return added;
  }
  const { alerts, missedAt } = fresh();
  const known = new Set(alerts.map((each) => each.id));
  const news = added.filter((each) => !known.has(each.id));
  if (news.length > 0) {
    saveState({ alerts: capped([...news, ...alerts]), missedAt });
  }
  return news;
}

function asRead(alert: Alert): Alert {
  return { ...alert, read: true };
}

function markRead(id: string): void {
  const state = fresh();
  saveState({ ...state, alerts: state.alerts.map((each) => (each.id === id ? asRead(each) : each)) });
}

/** Marks everything read except extreme alerts, which are read one by one (DESIGN.md §10.5). */
function markAllRead(): void {
  const state = fresh();
  const alerts = state.alerts.map((each) => (each.severity === "extreme" ? each : asRead(each)));
  saveState({ ...state, alerts });
}

/** The stream lost changes it couldn't replay: the center says so once. */
function noteMissed(at: Date): void {
  saveState({ ...fresh(), missedAt: at.toISOString() });
}

function decodeSeen(stored: string): Seen | undefined {
  const warning = stored.endsWith(WARNED);
  const word = warning ? stored.slice(0, -WARNED.length) : stored;
  const parsed = severity.safeParse(word);
  return parsed.success ? { severity: parsed.data, warning } : undefined;
}

function encodeSeen({ severity: level, warning }: { severity: Severity; warning: boolean }): string {
  return warning ? `${level}${WARNED}` : level;
}

function decodeRegion(stored: z.infer<typeof regionBaseline>): RegionBaseline {
  const events: Record<string, Seen> = {};
  for (const [id, value] of Object.entries(stored.events)) {
    const seen = decodeSeen(value);
    if (seen !== undefined) {
      events[id] = seen;
    }
  }
  return stored.key === undefined
    ? { seeded: stored.seeded, events }
    : { seeded: stored.seeded, key: stored.key, events };
}

/** Read afresh each time: the tab that writes it can change, and it is read a few times a minute. */
function baseline(): Baseline {
  const stored = readStored(BASELINE_KEY, VERSION, baselineSchema, {});
  return Object.fromEntries(Object.entries(stored).map(([id, region]) => [id, decodeRegion(region)]));
}

function setBaseline(next: Baseline): void {
  const stored = Object.fromEntries(
    Object.entries(next).map(([id, region]) => [
      id,
      {
        seeded: region.seeded,
        key: region.key,
        events: Object.fromEntries(Object.entries(region.events).map(([event, seen]) => [event, encodeSeen(seen)])),
      },
    ]),
  );
  writeStored(BASELINE_KEY, VERSION, stored);
}

/** Settings' Clear: forgets every alert and the baseline, here and in other tabs. */
function clearAlerts(): void {
  removeStored(ALERTS_KEY);
  removeStored(BASELINE_KEY);
  cache.state = EMPTY;
  notify();
}

/** The one `storage` listener, while anyone listens: another tab's write empties the cache once. */
const storage: { stop: Unsubscribe | undefined } = { stop: undefined };

function subscribeAlerts(listener: () => void): Unsubscribe {
  listeners.add(listener);
  storage.stop ??= subscribeStored(ALERTS_KEY, () => {
    cache.state = undefined;
    notify();
  });
  return () => {
    listeners.delete(listener);
    if (listeners.size === 0) {
      storage.stop?.();
      storage.stop = undefined;
    }
  };
}

function useAlertState(): AlertState {
  return useSyncExternalStore(subscribeAlerts, alertState, () => EMPTY);
}

function unreadCount(alerts: readonly Alert[]): number {
  return alerts.filter((each) => !each.read).length;
}

function resetAlertsForTests(): void {
  cache.state = undefined;
}

export type { AlertState };
export {
  addAlerts,
  alertState,
  baseline,
  clearAlerts,
  markAllRead,
  markRead,
  MAX_ALERTS,
  noteMissed,
  resetAlertsForTests,
  setBaseline,
  subscribeAlerts,
  unreadCount,
  useAlertState,
};
