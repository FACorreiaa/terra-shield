import type { HazardEvent } from "@shield/api-client";
import { useMemo } from "react";

import type { View } from "@/domain/viewport.ts";
import type { SourceLookup } from "@/features/events/sourceLookup.ts";
import { useReplay } from "@/features/replay/replayContext.ts";

import { useLayerSelection } from "./layerEvents.ts";
import type { LiveMap } from "./liveMapContext.ts";
import { useMapEvents } from "./useMapEvents.ts";
import { useMapFilters } from "./useMapFilters.ts";
import { useSourceHealth } from "./useSourceHealth.ts";

interface MapDataInput {
  view: View;
  selection: { selectedId: string | undefined; chosen: HazardEvent | undefined };
  now: Date;
  onArrival: (event: HazardEvent, animate: boolean) => void;
}

/** What the map, the list and the detail show: live, or the past minute being replayed. */
type MapData = Pick<
  LiveMap,
  | "ash"
  | "clusters"
  | "conflicts"
  | "detail"
  | "detections"
  | "drawn"
  | "events"
  | "failure"
  | "known"
  | "list"
  | "query"
  | "selected"
  | "selectedShape"
  | "setQuery"
  | "shown"
  | "sources"
  | "staleSources"
  | "status"
>;

/** The filters, the events, the selection among them and their sources' health. */
function useMapData({ view, selection, now, onArrival }: MapDataInput): { data: MapData; lookup: SourceLookup } {
  const { at } = useReplay();
  const replaying = at !== undefined;
  const { query, setQuery, detections, conflicts, ash } = useMapFilters(view, replaying);
  const { selectedId } = selection;
  const map = useMapEvents({ view, query, selectedId, now, onArrival, at });
  const { events, shown, list, clusters, status, failure, current } = map;
  const layers = useLayerSelection(selection, { list, current, replaying }, { conflicts, ash });
  const { selected, detail, selectedShape, known, drawn } = layers;
  const { sources, staleSources, lookup } = useSourceHealth(now, replaying);
  const what = useMemo(
    () => ({ events, shown, list, clusters, status, failure }),
    [events, shown, list, clusters, status, failure],
  );
  const chosen = useMemo(
    () => ({ selected, detail, selectedShape, known, drawn }),
    [selected, detail, selectedShape, known, drawn],
  );
  const data = useMemo(
    () => ({ ...what, ...chosen, query, setQuery, detections, conflicts, ash, sources, staleSources }),
    [what, chosen, query, setQuery, detections, conflicts, ash, sources, staleSources],
  );
  return { data, lookup };
}

export { useMapData };
