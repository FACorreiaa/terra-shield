import { keepPreviousData, useQuery } from "@tanstack/react-query";
import type { FeatureCollection } from "geojson";
import { useCallback, useMemo } from "react";

import type { FrontWeek } from "@/domain/frontLine.ts";

import { fetchFrontWeek, fetchShapes } from "./frontApi.ts";
import { frontFeatures } from "./frontLayer.ts";

/** VIINA publishes about once a day; once an hour finds a new day soon enough. */
const WEEK_MS = 3_600_000;

interface FrontData {
  week: FrontWeek | undefined;
  /**
   * The week's places joined to their cells, for the map. The cells load after the week; while a
   * new cells file loads, the last one's places stay drawn.
   */
  places: FeatureCollection | undefined;
  /** The week is here and its cells are on their way: nothing on the map yet. */
  loading: boolean;
  /** The week or its cells didn't load, or the cells match none of the week's places. */
  failed: boolean;
  /** The server hasn't loaded VIINA yet, or has no published days: "no data yet", not a failure. */
  notYet: boolean;
  retry: () => void;
}

function isWeek(value: unknown): value is FrontWeek {
  return typeof value === "object" && value !== null && "version" in value && "shapesUrl" in value;
}

/**
 * The old answer when the new one is the same VIINA release with the same shapes file: the same
 * week, so the map isn't handed ~6,000 shapes again each hour. TanStack's own sharing can't see
 * into the week's Map.
 */
function sameWeek(old: unknown, next: unknown): unknown {
  return isWeek(old) && isWeek(next) && old.version === next.version && old.shapesUrl === next.shapesUrl ? old : next;
}

/** The week names at least one place: held by Russia or contested on some day, or changed hands. */
function namesPlaces(week: FrontWeek | undefined): boolean {
  if (week === undefined) {
    return false;
  }
  return week.holds.size > 0 || week.days.some((day) => day.changes.toRussia.length + day.changes.toUkraine.length > 0);
}

/** The week while the layer is on, then its shapes, which are kept for good under their address. */
function useFrontData(shown: boolean): FrontData {
  const week = useQuery({
    queryKey: ["front-line"],
    queryFn: ({ signal }) => fetchFrontWeek(signal),
    enabled: shown,
    staleTime: WEEK_MS,
    refetchInterval: WEEK_MS,
    structuralSharing: sameWeek,
  });
  // An empty week has no places to draw: no cells to fetch.
  const url = (week.data?.days.length ?? 0) > 0 ? week.data?.shapesUrl : undefined;
  const shapes = useQuery({
    queryKey: ["front-line-shapes", url],
    queryFn: ({ signal }) => fetchShapes(url ?? "", signal),
    enabled: shown && url !== undefined,
    staleTime: Number.POSITIVE_INFINITY,
    gcTime: Number.POSITIVE_INFINITY,
    // A new release usually names a new file: keep the last cells drawn until it arrives.
    placeholderData: keepPreviousData,
  });
  const data = week.data ?? undefined;
  const cells = shapes.data;
  const joined = useMemo(
    () => (data === undefined || cells === undefined ? undefined : frontFeatures(data, cells)),
    [data, cells],
  );
  // A week naming places whose cells match none of them is wrong, not empty: say so rather than draw nothing.
  const unmatched = joined !== undefined && joined.features.length === 0 && namesPlaces(data);
  const { refetch: refetchWeek } = week;
  const { refetch: refetchShapes, isError: shapesFailed } = shapes;
  const retry = useCallback(() => {
    void refetchWeek();
    if (shapesFailed) {
      void refetchShapes();
    }
  }, [refetchWeek, refetchShapes, shapesFailed]);
  // A failed refetch keeps the last answer: only a query with nothing to show has failed.
  const failed = (week.isError && week.data === undefined) || (shapes.isError && cells === undefined) || unmatched;
  return {
    week: data,
    places: unmatched ? undefined : joined,
    loading: data !== undefined && data.days.length > 0 && cells === undefined && !failed,
    notYet: week.data === null || data?.days.length === 0,
    failed,
    retry,
  };
}

export type { FrontData };
export { useFrontData };
