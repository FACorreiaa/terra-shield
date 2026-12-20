import type { Map as MapLibreMap } from "maplibre-gl";
import type { ReactNode } from "react";
import { useCallback } from "react";

import { useFlightsLayer } from "@/features/flights/flightsContext.ts";
import { FlightsOnMap } from "@/features/flights/FlightsOnMap.tsx";
import { useFrontLine } from "@/features/frontLine/frontLineContext.ts";
import { FrontOnMap } from "@/features/frontLine/FrontOnMap.tsx";
import { RegionOnMap } from "@/features/regions/RegionOnMap.tsx";

/** What the overlays need from the shell: the selected aircraft and what a press on the map opens. */
interface Overlays {
  aircraftHex: string | undefined;
  onSelectAircraft: (hex: string) => void;
  onOpenFront: (date: string) => void;
}

/** Front line changes, the saved region's outline and the live flights' canvas layers, for the hazard map to draw once it has a map. */
function useOverlayLayers({
  aircraftHex,
  onSelectAircraft,
  onOpenFront,
}: Overlays): (map: MapLibreMap, styleEpoch: number) => ReactNode {
  const { list } = useFlightsLayer();
  const { shown, places, day, week } = useFrontLine();
  const date = day === undefined ? undefined : week?.days[day]?.date;
  return useCallback(
    (live: MapLibreMap, styleEpoch: number): ReactNode => (
      <>
        <FrontOnMap
          map={live}
          styleEpoch={styleEpoch}
          places={shown ? places : undefined}
          day={day}
          date={shown ? date : undefined}
          onOpen={onOpenFront}
        />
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
    [shown, places, day, date, list, aircraftHex, onSelectAircraft, onOpenFront],
  );
}

export { useOverlayLayers };
