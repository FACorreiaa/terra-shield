import type { ReactElement, ReactNode } from "react";
import { useMemo, useState } from "react";

import type { View } from "@/domain/viewport.ts";
import { FlightsProvider } from "@/features/flights/FlightsProvider.tsx";
import { FrontLineProvider } from "@/features/frontLine/FrontLineProvider.tsx";
import { useNow } from "@/lib/useNow.ts";

import type { LiveMap } from "./liveMapContext.ts";
import { LiveMapContext } from "./liveMapContext.ts";
import { useArrivals } from "./useArrivals.ts";
import { useMapData } from "./useMapData.ts";
import { useSelection } from "./useSelection.ts";
import { SourceLookupContext } from "./useSourceHealth.ts";

/**
 * The view before the map reports one: the world as the opening globe shows it (MapLibre zoom 1–2,
 * API zoom 2 at phone and desktop sizes), so the map's first report doesn't load everything again.
 */
const WHOLE_WORLD: View = { zoom: 2, bbox: "-180,-85,180,85" };

/**
 * Holds the live map's state above the routes and both shells, so neither a route change nor
 * crossing the 1024 px breakpoint resets the view or the filters. The selection is in the address.
 */
function LiveMapProvider({ children }: { children: ReactNode }): ReactElement {
  const [view, setView] = useState<View>(WHOLE_WORLD);
  const selection = useSelection();
  const { aircraftHex, selectAircraft } = selection;
  const [map, setMap] = useState<LiveMap["map"]>();
  const now = useNow();
  const arriving = useArrivals();
  const { data, lookup } = useMapData({ view, selection, now, onArrival: arriving.note });
  const value = useMemo<LiveMap>(
    () => ({ view, setView, map, setMap, now, ...selection, ...data, ...arriving }),
    [view, map, now, selection, data, arriving],
  );
  return (
    <LiveMapContext value={value}>
      <SourceLookupContext value={lookup}>
        <FlightsProvider view={view} aircraftHex={aircraftHex} selectAircraft={selectAircraft}>
          <FrontLineProvider>{children}</FrontLineProvider>
        </FlightsProvider>
      </SourceLookupContext>
    </LiveMapContext>
  );
}

export { LiveMapProvider };
