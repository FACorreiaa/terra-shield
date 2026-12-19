import { useQuery } from "@tanstack/react-query";
import type { FeatureCollection } from "geojson";
import { useCallback } from "react";

import type { FrontWeek } from "@/domain/frontLine.ts";

import { fetchFrontWeek, fetchShapes } from "./frontApi.ts";

/** VIINA publishes about once a day; once an hour finds a new day soon enough. */
const WEEK_MS = 3_600_000;

interface FrontData {
  week: FrontWeek | undefined;
  /** The shapes for `week`; they load after it, and fail on their own. */
  shapes: FeatureCollection | undefined;
  /** The week or its shapes didn't load. */
  failed: boolean;
  /** The server hasn't loaded VIINA yet: "no data yet", not a failure. */
  notYet: boolean;
  retry: () => void;
}

/** The week while the layer is on, then its shapes, which are kept for good under their address. */
function useFrontData(shown: boolean): FrontData {
  const week = useQuery({
    queryKey: ["front-line"],
    queryFn: ({ signal }) => fetchFrontWeek(signal),
    enabled: shown,
    staleTime: WEEK_MS,
    refetchInterval: WEEK_MS,
  });
  const url = week.data?.shapesUrl;
  const shapes = useQuery({
    queryKey: ["front-line-shapes", url],
    queryFn: ({ signal }) => fetchShapes(url ?? "", signal),
    enabled: shown && url !== undefined,
    staleTime: Number.POSITIVE_INFINITY,
    gcTime: Number.POSITIVE_INFINITY,
  });
  const { refetch: refetchWeek } = week;
  const { refetch: refetchShapes, isError: shapesFailed } = shapes;
  const retry = useCallback(() => {
    void refetchWeek();
    if (shapesFailed) {
      void refetchShapes();
    }
  }, [refetchWeek, refetchShapes, shapesFailed]);
  return {
    week: week.data ?? undefined,
    shapes: shapes.data,
    notYet: week.data === null,
    // A failed refetch keeps the last answer: only a query with nothing to show has failed.
    failed: (week.isError && week.data === undefined) || (shapes.isError && shapes.data === undefined),
    retry,
  };
}

export type { FrontData };
export { useFrontData };
