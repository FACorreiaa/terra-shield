import type { HazardEvent } from "@shield/api-client";

import type { Alert, Baseline } from "@/domain/alerts.ts";
import { deriveAlerts, forgetEvent, matchRegions, regionKey, seedRegion, unseedAll } from "@/domain/alerts.ts";
import type { Region } from "@/domain/regions.ts";
import type { LiveUpdate } from "@/lib/live/liveChange.ts";

/** A region's events now, and whether that is all of them (the server caps an answer). */
interface Loaded {
  events: readonly HazardEvent[];
  complete: boolean;
}

/** What the watcher needs from the app; replaceable in tests. */
interface WatchEnv {
  /** Whether this tab holds the stream: only it judges and writes. */
  leading: () => boolean;
  /** The stream has caught up; before that, changes are a replay of what was missed. */
  ready: () => boolean;
  regions: () => readonly Region[];
  baseline: () => Baseline;
  setBaseline: (next: Baseline) => void;
  /** Stores the alerts and returns the ones it didn't have yet. */
  addAlerts: (alerts: readonly Alert[]) => readonly Alert[];
  noteMissed: (at: Date) => void;
  /** The region's events now; `fresh` when a cached answer won't do (after a reset). */
  load: (region: Region, fresh: boolean) => Promise<Loaded>;
  /** Shows the browser's notification, if the region asks for one now. */
  announce: (alert: Alert, region: Region) => void;
  now: () => Date;
}

/** A silence shorter than this is not an absence: what the stream replays after it is as good as live, and notifies. */
const SHORT_DROP_MS = 300_000;

interface Watcher {
  /** One step of the stream. */
  hear: (update: LiveUpdate) => void;
  /** The saved regions changed: seed new or changed ones, forget deleted ones. */
  regionsChanged: () => void;
}

/** Seeding: one round of loads at a time, each checked on return against what changed meanwhile. */
interface Seeder {
  /** Seeds every region not seeded yet; asked during a round, another round follows. */
  seedMissing: (fresh: boolean) => void;
  /** A reset: loads begun before it are stale. */
  reset: () => void;
  /** The stream spoke of this event: a load under way doesn't overrule it. */
  heard: (eventId: string) => void;
}

/**
 * A load takes a while, and the world moves on meanwhile: a load that started before a reset, or
 * for a region since edited or deleted, or in a tab that has since lost the stream, is dropped and
 * the region seeded again; what the stream said during a load is kept over the load's older answer.
 */
function seeder(env: WatchEnv): Seeder {
  let seeding = false;
  /** Asked for while a round ran: another round follows, fresh if any asker wanted it. */
  const again = { wanted: false, fresh: false };
  /** Bumped by each reset: a load begun before one is stale. */
  let resets = 0;
  /** Events the stream spoke of since the current round began. */
  let spoken = new Set<string>();

  async function seedOne(region: Region, fresh: boolean): Promise<void> {
    const began = resets;
    try {
      const loaded = await env.load(region, fresh);
      const now = env.regions().find((each) => each.id === region.id);
      const current = now !== undefined && regionKey(now) === regionKey(region);
      if (began !== resets || !current || !env.leading()) {
        return;
      }
      env.setBaseline(seedRegion(env.baseline(), region, { ...loaded, heard: spoken }));
    } catch {
      // Tried again on the stream's next word (a heartbeat every 20 s).
    }
  }

  function seedMissing(fresh: boolean): void {
    if (seeding) {
      again.wanted = true;
      again.fresh ||= fresh;
      return;
    }
    const known = env.baseline();
    const waiting = env.regions().filter((region) => known[region.id]?.seeded !== true);
    if (waiting.length === 0) {
      return;
    }
    seeding = true;
    spoken = new Set();
    const round = async (): Promise<void> => {
      await Promise.all(waiting.map((region) => seedOne(region, fresh)));
      seeding = false;
      if (again.wanted) {
        const { fresh: freshNext } = again;
        again.wanted = false;
        again.fresh = false;
        seedMissing(freshNext);
      }
    };
    void round();
  }

  return {
    seedMissing,
    reset: () => {
      resets += 1;
    },
    heard: (eventId) => {
      spoken.add(eventId);
    },
  };
}

/** Writes the baseline only when it changed. */
function update(env: WatchEnv, change: (before: Baseline) => Baseline): void {
  const before = env.baseline();
  const after = change(before);
  if (after !== before) {
    env.setBaseline(after);
  }
}

/** Announces each alert; a browser that refuses (one with notifications in name only) never stops the stream. */
function announceAll(env: WatchEnv, alerts: readonly Alert[]): void {
  const regions = env.regions();
  for (const alert of alerts) {
    const region = regions.find((each) => each.id === alert.regionId);
    try {
      if (region !== undefined) {
        env.announce(alert, region);
      }
    } catch {
      // The alert is in the center either way.
    }
  }
}

/**
 * Turns the stream into alerts for the saved regions (DESIGN.md §10.5), in the tab that holds the
 * stream. A region is seeded from a load before its updates count, so its first alert is a real change.
 */
function alertWatcher(env: WatchEnv): Watcher {
  const seeds = seeder(env);
  /** When this tab last heard the stream, its own or relayed; a heartbeat counts. */
  let lastWord: number | undefined = undefined;
  /** The stream has been out of touch for long (a page just opened, a sleep, a long drop) and hasn't caught up since. */
  let away = true;

  /**
   * A word after a long silence starts an absence, and only `ready` ends it: a socket that outlived
   * a sleep may deliver one old word before it fails, and that is no sign of being back.
   */
  function keepTime(change: LiveUpdate["change"]): void {
    const now = env.now().getTime();
    if (change?.kind === "ready") {
      away = false;
    } else if (lastWord === undefined) {
      // A tab opened beside one that is already live.
      away = !env.ready();
    } else if (Math.abs(now - lastWord) > SHORT_DROP_MS) {
      // Either way: a clock set back says nothing of how long it was.
      away = true;
    }
    lastWord = now;
  }

  function judge(event: HazardEvent, created: boolean): void {
    seeds.heard(event.id);
    if (event.status !== "active") {
      // Resolved: out of every region's rule, so its baseline entry goes.
      update(env, (before) => forgetEvent(before, event.id));
      return;
    }
    const heard = { created, event, replayed: away && !env.ready(), now: env.now() };
    let found: readonly Alert[] = [];
    update(env, (before) => {
      const { alerts, baseline } = deriveAlerts(env.regions(), before, heard);
      found = alerts;
      return baseline;
    });
    announceAll(env, env.addAlerts(found));
  }

  function hear({ change }: LiveUpdate): void {
    // Followers too: the next one to take the stream knows how long it was gone.
    keepTime(change);
    if (!env.leading() || env.regions().length === 0) {
      return;
    }
    if (change?.kind === "created" || change?.kind === "upsert") {
      judge(change.event, change.kind === "created");
    } else if (change?.kind === "removed") {
      seeds.heard(change.id);
      update(env, (before) => forgetEvent(before, change.id));
    } else if (change?.kind === "reset") {
      seeds.reset();
      env.setBaseline(unseedAll(env.baseline()));
      env.noteMissed(env.now());
      seeds.seedMissing(true);
      return;
    }
    seeds.seedMissing(false);
  }

  function regionsChanged(): void {
    if (env.leading()) {
      update(env, (before) => matchRegions(before, env.regions()));
      seeds.seedMissing(false);
    }
  }

  return { hear, regionsChanged };
}

export type { Loaded, WatchEnv, Watcher };
export { alertWatcher };
