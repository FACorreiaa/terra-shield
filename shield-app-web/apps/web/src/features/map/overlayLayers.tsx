import type { Map as MapLibreMap } from "maplibre-gl";
import type { ReactNode } from "react";
import { useCallback } from "react";

import { useFlightsLayer } from "@/features/flights/flightsContext.ts";
import { FlightsOnMap } from "@/features/flights/FlightsOnMap.tsx";
import { RegionOnMap } from "@/features/regions/RegionOnMap.tsx";

/** The live flights' canvas layers and the saved region's outline, for the hazard map to draw once it has a map. */
function useOverlayLayers(
  aircraftHex: string | undefined,
  onSelectAircraft: (hex: string) => void,
): (map: MapLibreMap, styleEpoch: number) => ReactNode {
  const { list } = useFlightsLayer();
  return useCallback(
    (live: MapLibreMap, styleEpoch: number): ReactNode => (
      <>
        <RegionOnMap map={live} styleEpoch={styleEpoch} />
        <FlightsOnMap
          map={live}
          styleEpoch={styleEpoch}
          aircraft={list?.aircraft}
          selectedHex={aircraftHex}
          onSelect={onSelectAircraft}
        />
      </>
    ),
    [list, aircraftHex, onSelectAircraft],
  );
}

export { useOverlayLayers };
