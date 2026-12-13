import type { EventList, HazardEvent } from "@shield/api-client";
import { useQuery } from "@tanstack/react-query";
import { useMemo } from "react";

import { ASH_QUERY, toApiQuery } from "@/domain/filters.ts";
import { sortedForDisplay } from "@/domain/sort.ts";
import type { View } from "@/domain/viewport.ts";
import { requestEvents } from "@/features/events/useEvents.ts";
import { toggleShowsAsh } from "@/features/filters/filterPrefs.ts";
import { sameSession, useLastGood, useSession } from "@/features/map/layerSession.ts";
import { useNeverLoaded } from "@/features/sources/useSources.ts";

/** The volcanic-ash layer (ADR 38) as the map, its legend and the list need it. */
interface Ash {
  /** Whether the person has the layer on. */
  shown: boolean;
  /** The answer shown: undefined while off and before the first answer; through a failure, the last. */
  list: EventList | undefined;
  /** Its advisories in display order; none while off. */
  events: readonly HazardEvent[];
  /** The last load failed (the legend says so; the events' banner doesn't). */
  failed: boolean;
  /** Loads again now (the refresh shortcut); nothing while the layer is off. */
  refetch: () => void;
  /** Turns the layer on or off (the `v` shortcut). */
  toggle: () => void;
}

/** The source is read every 10 minutes; ash isn't streamed, so the layer asks as often. */
const ASH_MS = 600_000;
/**
 * Asked at this zoom or closer, so the server never groups them: a handful of volcanoes at most, each
 * with its cloud, and a cluster would hide the clouds.
 */
const UNGROUPED_ZOOM = 6;

const NO_EVENTS: readonly HazardEvent[] = [];

/**
 * `GET /v1/events?type=volcanic_ash` for the map's view while the layer is on: its own answer, never
 * in the hazards' counts, list, toasts or alerts (ADR 38). Its key isn't `events`, so the live stream
 * never patches or reloads it.
 */
function useAsh(view: View, shown: boolean): Ash {
  const session = useSession(shown);
  const noData = useNeverLoaded("vaac-washington");
  const zoom = Math.max(view.zoom, UNGROUPED_ZOOM);
  const query = useQuery({
    // As the conflicts': the source's first load asks again at once.
    queryKey: ["ash", session, zoom, view.bbox, noData],
    queryFn: ({ signal }) =>
      requestEvents(
        { ...toApiQuery(ASH_QUERY), zoom, ...(view.bbox === undefined ? {} : { bbox: view.bbox }) },
        signal,
      ),
    enabled: shown,
    placeholderData: (previous, previousQuery) => (sameSession(previousQuery, session) ? previous : undefined),
    staleTime: ASH_MS,
    refetchInterval: ASH_MS,
  });
  const last = useLastGood(query, shown, session);
  const list = shown ? (query.data ?? last) : undefined;
  const failed = shown && query.isError;
  const { refetch } = query;
  const events = useMemo(() => (list === undefined ? NO_EVENTS : sortedForDisplay(list.events)), [list]);
  return useMemo(
    () => ({
      shown,
      list,
      events,
      failed,
      refetch: () => {
        if (shown) {
          void refetch();
        }
      },
      toggle: toggleShowsAsh,
    }),
    [shown, list, events, failed, refetch],
  );
}

export type { Ash };
export { useAsh };
