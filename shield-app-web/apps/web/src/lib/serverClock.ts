import { useMemo, useSyncExternalStore } from "react";

import { useNow } from "./useNow.ts";

/** Less than this apart, the browser's clock is good enough: replay works to the minute. */
const TOLERANCE_MS = 60_000;

/** How far the server's clock is from this browser's, in ms; 0 until a refusal says otherwise. */
const clock = { skew: 0 };
const listeners = new Set<() => void>();

/**
 * The server's time, from an answer that refused a minute still to come: this browser's clock runs
 * ahead. Replay then builds its frames on the server's time, so the bar never names a minute that
 * hasn't come.
 */
function noteServerTime(server: Date, local: number): void {
  const skew = server.getTime() - local;
  if (Math.abs(skew) < TOLERANCE_MS || skew === clock.skew) {
    return;
  }
  clock.skew = skew;
  for (const listener of listeners) {
    listener();
  }
}

/**
 * A frame's answer, taken fresh from the server: once its `Date` agrees with this browser's clock
 * again (the clock was corrected), the skew heard before is forgotten and replay is on this clock.
 * Never sets a skew: a cached answer carries an old `Date`, which would only look like a clock ahead.
 */
function noteServerAgrees(server: Date | undefined, local: number): void {
  if (server === undefined || clock.skew === 0 || Math.abs(server.getTime() - local) >= TOLERANCE_MS) {
    return;
  }
  clock.skew = 0;
  for (const listener of listeners) {
    listener();
  }
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

function skewNow(): number {
  return clock.skew;
}

/** The server's time now, by this browser's clock and the skew heard so far. */
function serverNow(): Date {
  return new Date(Date.now() + clock.skew);
}

/** As `useNow`, on the server's clock: ticks every 30 s, and at once when a skew is heard. */
function useServerNow(): Date {
  const now = useNow();
  const skew = useSyncExternalStore(subscribe, skewNow);
  return useMemo(() => new Date(now.getTime() + skew), [now, skew]);
}

/** For tests: forget the skew. */
function resetServerClock(): void {
  clock.skew = 0;
}

export { noteServerAgrees, noteServerTime, resetServerClock, serverNow, useServerNow };
