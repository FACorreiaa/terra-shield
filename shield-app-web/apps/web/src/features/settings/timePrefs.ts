import { useSyncExternalStore } from "react";
import { z } from "zod";

import type { ClockZone } from "@/domain/freshness.ts";
import type { Unsubscribe } from "@/lib/storage.ts";
import { readStored, removeStored, subscribeStored, writeStored } from "@/lib/storage.ts";

/** Whose clock times are shown in, kept across visits and shared between tabs (`shield.time` v1). */
interface TimePrefs {
  readonly zone: ClockZone;
}

const KEY = "shield.time";
const VERSION = 1;
const schema = z.object({ zone: z.enum(["local", "utc"]) });
/** The device's own clock (owner, 2026-12-16): UTC is the option, for those who want it. */
const DEFAULTS: TimePrefs = { zone: "local" };

const listeners = new Set<() => void>();
/** The last value read, so `useSyncExternalStore` sees the same object until it changes. */
const cache: { prefs: TimePrefs | undefined } = { prefs: undefined };

function timePrefs(): TimePrefs {
  cache.prefs ??= readStored(KEY, VERSION, schema, DEFAULTS);
  return cache.prefs;
}

function notify(): void {
  for (const listener of listeners) {
    listener();
  }
}

function setClockZone(zone: ClockZone): void {
  if (timePrefs().zone === zone) {
    return;
  }
  cache.prefs = { ...timePrefs(), zone };
  writeStored(KEY, VERSION, cache.prefs);
  notify();
}

/** Settings' Clear: forgets the saved choice, here and, through storage, in other tabs. */
function clearTimePrefs(): void {
  removeStored(KEY);
  cache.prefs = DEFAULTS;
  notify();
}

/** Calls `listener` when the choice changes here or in another tab. */
function subscribeTimePrefs(listener: () => void): Unsubscribe {
  listeners.add(listener);
  const stopStorage = subscribeStored(KEY, () => {
    cache.prefs = undefined;
    listener();
  });
  return () => {
    listeners.delete(listener);
    stopStorage();
  };
}

/** The zone every time label is written in. */
function useClockZone(): ClockZone {
  return useSyncExternalStore(subscribeTimePrefs, timePrefs, () => DEFAULTS).zone;
}

/** Forgets the cached value so a test reads storage afresh. */
function resetTimePrefsForTests(): void {
  cache.prefs = undefined;
}

export type { TimePrefs };
export { clearTimePrefs, resetTimePrefsForTests, setClockZone, timePrefs, useClockZone };
