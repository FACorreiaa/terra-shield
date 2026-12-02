import type { EventList } from "@shield/api-client";
import type { QueryClient, UseQueryOptions, UseQueryResult } from "@tanstack/react-query";
import { keepPreviousData, useQueries, useQuery } from "@tanstack/react-query";
import { useMemo } from "react";

import type { Region, RegionAnswer } from "@/domain/regions.ts";
import { regionAnswer, regionRequest } from "@/domain/regions.ts";
import { requestEvents } from "@/features/events/useEvents.ts";

/** Below the server's `max-age=15` a refetch would only re-hit its cache (ADR 16). */
const STALE_MS = 15_000;
const REFETCH_MS = 60_000;

type RegionShape = Pick<Region, "area" | "filters">;

/** What a region shows, once its answer is in: by the one rule the card, the page and the alerts share. */
type RegionView = RegionAnswer;

/** The server's answer for the region's country or box: a superset, which `regionView` narrows. */
function regionEventsQuery(region: RegionShape): UseQueryOptions<EventList, Error, EventList> {
  const request = regionRequest(region);
  return {
    queryKey: ["region-events", request],
    queryFn: ({ signal }) => requestEvents(request, signal),
    placeholderData: keepPreviousData,
    staleTime: STALE_MS,
    refetchInterval: REFETCH_MS,
  };
}

/** The same answer for a one-off fetch (the alerts' baseline); `fresh` skips a cached one. */
function fetchRegionEvents(client: QueryClient, region: RegionShape, fresh: boolean): Promise<EventList> {
  const request = regionRequest(region);
  return client.query({
    queryKey: ["region-events", request],
    queryFn: ({ signal }) => requestEvents(request, signal),
    staleTime: fresh ? 0 : STALE_MS,
  });
}

function regionView(region: RegionShape, data: EventList | undefined): RegionView | undefined {
  if (data === undefined) {
    return undefined;
  }
  return regionAnswer(region, data);
}

/** One region's events, refreshed each minute like the map. */
function useRegionEvents(region: RegionShape): { query: UseQueryResult<EventList>; view: RegionView | undefined } {
  const query = useQuery(regionEventsQuery(region));
  const { data } = query;
  const view = useMemo(() => regionView(region, data), [region, data]);
  return { query, view };
}

/** Every saved region's events at once, for the list's order (most severe first). */
function useRegionsEvents(regions: readonly Region[]): (RegionView | undefined)[] {
  return useQueries({
    queries: regions.map((region) => regionEventsQuery(region)),
    combine: (results) =>
      results.map((result, index) => {
        const region = regions[index];
        return region === undefined ? undefined : regionView(region, result.data);
      }),
  });
}

export type { RegionView };
export { fetchRegionEvents, regionView, useRegionEvents, useRegionsEvents };
