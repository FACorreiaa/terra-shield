import { useCallback } from "react";

import { useLiveMap } from "@/app/shell/liveMapContext.ts";
import { usePage } from "@/app/shell/usePage.ts";
import { askContext } from "@/domain/askContext.ts";
import { useSavedFilters } from "@/features/filters/filterPrefs.ts";
import { useFlightsLayer } from "@/features/flights/flightsContext.ts";
import { useMapPrefs } from "@/features/map/mapPrefs.ts";
import { useRegions } from "@/features/regions/regionStore.ts";

/** The app's state now, as the next message's `context` (docs/agent.md). */
function useAskContext(): () => Record<string, unknown> {
  const { view, query, selectedId, aircraftHex } = useLiveMap();
  const { projection } = useMapPrefs();
  const { showsDetections, showsConflicts } = useSavedFilters();
  const { shown: showsFlights } = useFlightsLayer();
  const { country, regionId } = usePage();
  const regions = useRegions();
  return useCallback(
    () =>
      askContext({
        bbox: view.bbox,
        zoom: view.zoom,
        projection,
        query,
        layers: { detections: showsDetections, conflicts: showsConflicts, flights: showsFlights },
        selection: { eventId: selectedId, aircraftHex },
        page: { country, region: regions.find((region) => region.id === regionId)?.name },
        regions,
      }),
    [
      view,
      projection,
      query,
      showsDetections,
      showsConflicts,
      showsFlights,
      selectedId,
      aircraftHex,
      country,
      regionId,
      regions,
    ],
  );
}

export { useAskContext };
