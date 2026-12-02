import { SEVERITY_ORDER } from "@shield/api-client";
import { useSyncExternalStore } from "react";
import { z } from "zod";

import type { Region } from "@/domain/regions.ts";
import { MAX_NAME, MAX_REGIONS, MIN_RING } from "@/domain/regions.ts";
import type { EventType } from "@/domain/taxonomy.ts";
import { HAZARD_TYPES } from "@/domain/taxonomy.ts";
import type { Unsubscribe } from "@/lib/storage.ts";
import {
  readRawStored,
  readStored,
  removeStored,
  subscribeStored,
  writeRawStored,
  writeStored,
} from "@/lib/storage.ts";

/**
 * Saved regions, kept in this browser only and shared between its tabs (`shield.regions` v1). The
 * whole region is stored from the start, alert preferences included, so alerts (W9 part 3) never
 * need a new version: an old version would read as no regions at all.
 *
 * Each region is read on its own, so one this version can't read (a newer tab's) is skipped rather
 * than losing them all, and a hazard type it doesn't know is dropped from the filters. Before the
 * first write over a blob that didn't read cleanly, the blob is kept aside under `SPARE_KEY`.
 */
const KEY = "shield.regions";
const SPARE_KEY = "shield.regions.unread";
const VERSION = 1;

const severity = z.enum(SEVERITY_ORDER);
const kind = z.enum(["observed", "warning", "forecast"]);
const box = z.object({ west: z.number(), south: z.number(), east: z.number(), north: z.number() });
const coordinate = z.object({ latitude: z.number(), longitude: z.number() });
const clock = z.string().regex(/^\d{2}:\d{2}$/u);

const countryArea = z.object({ kind: z.literal("country"), iso2: z.string().regex(/^[A-Z]{2}$/u), box });
const boxArea = z.object({ kind: z.literal("box"), box });
const polygonArea = z.object({ kind: z.literal("polygon"), ring: z.array(coordinate).min(MIN_RING) });
const area = z.discriminatedUnion("kind", [countryArea, boxArea, polygonArea]);
const knownTypes = new Set<string>(HAZARD_TYPES);
function isHazardType(name: string): name is EventType {
  return knownTypes.has(name);
}
const types = z.array(z.string()).transform((names) => names.filter((name) => isHazardType(name)));
const kinds = z.array(kind);
const filters = z.object({ types, minimumSeverity: severity, kinds });
const quietHours = z.object({ from: clock, to: clock });
const prefs = z.object({
  minimumSeverity: severity,
  kinds,
  quietHours: quietHours.optional(),
  extremeBypass: z.boolean(),
  notify: z.boolean(),
});
const regionSchema = z.object({
  id: z.string().min(1),
  name: z.string().min(1).max(MAX_NAME),
  area,
  filters,
  prefs,
  createdAt: z.string(),
});

const entries = z.array(z.unknown());
const NONE: readonly Region[] = [];

const listeners = new Set<() => void>();
/** The last value read, so `useSyncExternalStore` sees the same list until it changes. */
const cache: { regions: readonly Region[] | undefined } = { regions: undefined };

type Stored = z.infer<typeof regionSchema>;

/** A stored region as the app's type: quiet hours present only when set. */
function fromStored(stored: Stored): Region {
  const { quietHours: quiet, ...rest } = stored.prefs;
  return { ...stored, prefs: quiet === undefined ? rest : { ...rest, quietHours: quiet } };
}

interface Read {
  regions: readonly Region[];
  /** False when something stored was not read: a newer version, corrupt JSON, a region skipped. */
  clean: boolean;
}

function read(): Read {
  const stored = readStored(KEY, VERSION, entries.optional(), undefined);
  if (stored === undefined) {
    return { regions: NONE, clean: readRawStored(KEY) === undefined };
  }
  const found: Region[] = [];
  for (const entry of stored) {
    const parsed = regionSchema.safeParse(entry);
    if (parsed.success) {
      found.push(fromStored(parsed.data));
    }
  }
  return { regions: found.slice(0, MAX_REGIONS), clean: found.length === stored.length };
}

function regions(): readonly Region[] {
  cache.regions ??= read().regions;
  return cache.regions;
}

/** The list as stored now, not as last cached: another tab may have written since. */
function fresh(): readonly Region[] {
  const now = read();
  if (!now.clean) {
    const raw = readRawStored(KEY);
    if (raw !== undefined && readRawStored(SPARE_KEY) === undefined) {
      writeRawStored(SPARE_KEY, raw);
    }
  }
  return now.regions;
}

function save(next: readonly Region[]): void {
  cache.regions = next;
  writeStored(KEY, VERSION, next);
  for (const listener of listeners) {
    listener();
  }
}

/** Adds a region; false when 25 are already saved (DESIGN.md §10.4 has no limit; the web keeps one). */
function addRegion(region: Region): boolean {
  const now = fresh();
  if (now.length >= MAX_REGIONS) {
    return false;
  }
  save([...now, region]);
  return true;
}

function updateRegion(region: Region): void {
  save(fresh().map((each) => (each.id === region.id ? region : each)));
}

function removeRegion(id: string): void {
  save(fresh().filter((each) => each.id !== id));
}

/** Settings' Clear: forgets every region, here and, through storage, in other tabs. */
function clearRegions(): void {
  removeStored(KEY);
  removeStored(SPARE_KEY);
  cache.regions = NONE;
  for (const listener of listeners) {
    listener();
  }
}

/** Calls `listener` when the regions change here or in another tab. */
function subscribeRegions(listener: () => void): Unsubscribe {
  listeners.add(listener);
  const stopStorage = subscribeStored(KEY, () => {
    cache.regions = undefined;
    listener();
  });
  return () => {
    listeners.delete(listener);
    stopStorage();
  };
}

function useRegions(): readonly Region[] {
  return useSyncExternalStore(subscribeRegions, regions, () => NONE);
}

/** Forgets the cached list so a test reads storage afresh. */
function resetRegionsForTests(): void {
  cache.regions = undefined;
}

export {
  addRegion,
  clearRegions,
  regions,
  removeRegion,
  resetRegionsForTests,
  subscribeRegions,
  updateRegion,
  useRegions,
};
