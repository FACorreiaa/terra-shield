import { useQueryClient } from "@tanstack/react-query";
import { useRouter } from "@tanstack/react-router";
import { useEffect } from "react";

import { regions, subscribeRegions } from "@/features/regions/regionStore.ts";
import { fetchRegionEvents, regionView } from "@/features/regions/useRegionEvents.ts";
import { leaveReplay } from "@/features/replay/leaveReplay.ts";
import { liveFeed } from "@/lib/live/liveFeed.ts";

import { addAlerts, baseline, noteMissed, setBaseline } from "./alertStore.ts";
import type { Watcher } from "./alertWatch.ts";
import { alertWatcher } from "./alertWatch.ts";
import { announce } from "./notifications.ts";

/** The page's watcher: it lives as long as the live feed does, not as long as one layout. */
const page: { watcher: Watcher | undefined } = { watcher: undefined };

/**
 * Alerts for the saved regions while the app is open (DESIGN.md §10.5, web: browser-local). The
 * first map page starts the watcher with the live feed, and both stay for the page's life: the
 * tab holding the stream keeps judging after it goes to the landing page, or other tabs would wait
 * on it for nothing. Only that tab judges and writes; the others read the store.
 */
function useAlertWatch(): void {
  const client = useQueryClient();
  const router = useRouter();
  useEffect(() => {
    if (page.watcher !== undefined) {
      return;
    }
    const feed = liveFeed();
    const watcher = alertWatcher({
      leading: () => feed.leading,
      ready: () => feed.status.ready,
      regions,
      baseline,
      setBaseline,
      addAlerts,
      noteMissed,
      load: async (region, fresh) => {
        const view = regionView(region, await fetchRegionEvents(client, region, fresh));
        return { events: view?.events ?? [], complete: view?.summary.isLowerBound !== true };
      },
      announce: (alert, region) => {
        announce(alert, region, (eventId) => {
          // The alert is about now: its event opens on the live map.
          leaveReplay();
          void router.navigate({ to: "/map", search: { event: eventId } });
        });
      },
      now: () => new Date(),
    });
    page.watcher = watcher;
    feed.onUpdate((update) => {
      // Nothing here may reach the stream's read loop: a throw there would drop the connection.
      try {
        watcher.hear(update);
      } catch {
        // The next change is judged afresh.
      }
    });
    subscribeRegions(watcher.regionsChanged);
  }, [client, router]);
}

export { useAlertWatch };
