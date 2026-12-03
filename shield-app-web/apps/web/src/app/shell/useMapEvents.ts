import type { EventCluster, EventList, HazardEvent } from "@shield/api-client";
import type { UseQueryResult } from "@tanstack/react-query";

import type { EventQuery } from "@/domain/filters.ts";
import type { LiveStatus } from "@/domain/liveStatus.ts";
import type { View } from "@/domain/viewport.ts";
import { useEvents } from "@/features/events/useEvents.ts";

import { useLiveChanges } from "./useLiveChanges.ts";
import { useReplayed } from "./useReplayed.ts";
import { useDisplayed, useShownEvents } from "./useShownEvents.ts";

interface MapEventsInput {
  view: View;
  query: EventQuery;
  selectedId: string | undefined;
  now: Date;
  onArrival: (event: HazardEvent, animate: boolean) => void;
  /** The minute replayed (ADR 39); undefined while live. */
  at: Date | undefined;
}

interface MapEvents {
  events: UseQueryResult<EventList>;
  shown: EventList | undefined;
  list: readonly HazardEvent[];
  clusters: readonly EventCluster[];
  status: LiveStatus;
  failure: string | undefined;
  /** The events as they are now, whatever the map shows: what the selection's page is about. */
  current: readonly HazardEvent[];
}

const NO_EVENTS: readonly HazardEvent[] = [];

/** News isn't announced over a map of the past (alerts have their own watcher, and go on). */
function ignoreArrival(): void {
  // Nothing: the event is on the live map when replay ends.
}

/**
 * The map's events: loaded for the view and filters, kept current by the live stream, shown through
 * failures. While replaying, the past frame's instead; the live ones go on loading beside it, so the
 * way back is at once.
 */
function useMapEvents(input: MapEventsInput): MapEvents {
  const { view, query, now, at } = input;
  const replaying = at !== undefined;
  const events = useEvents(view, query);
  const liveAt = useLiveChanges({ ...input, events, onArrival: replaying ? ignoreArrival : input.onArrival });
  const live = useShownEvents(events, now, liveAt);
  const replayed = useReplayed(view, query, at);
  const map = replaying ? replayed : { ...live, events };
  const { list, clusters } = useDisplayed(map.shown);
  return { ...map, list, clusters, current: live.shown?.events ?? NO_EVENTS };
}

export { useMapEvents };
