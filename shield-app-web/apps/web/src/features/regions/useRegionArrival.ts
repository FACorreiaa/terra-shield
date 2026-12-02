import type { Map as MapLibreMap } from "maplibre-gl";
import { use, useEffect, useRef } from "react";

import { useLiveMap } from "@/app/shell/liveMapContext.ts";
import { SheetDetentSetter } from "@/app/shell/sheetDetents.ts";
import type { Region, RegionArea } from "@/domain/regions.ts";
import { areaBox } from "@/domain/regions.ts";
import { fitBox } from "@/features/map/fitBox.ts";
import { whenChromeRests } from "@/features/map/mapInsets.ts";

import { REGION_HEADING } from "./RegionHeader.tsx";
import { useShowRegion } from "./regionOverlay.ts";

/** A region is framed as a country is: with room around it, never closer than a region's zoom. */
const REGION_FIT = { breathingRoom: 32, maxZoom: 8 } as const;

/** Frames the area once the sheet or inspector has settled; the returned function drops the move. */
function frameArea(map: MapLibreMap, area: RegionArea): () => void {
  return whenChromeRests(() => {
    fitBox(map, areaBox(area), REGION_FIT);
  });
}

/**
 * Opening a region outlines it on the map and frames it once, lifts the phone's sheet to half height (the region
 * stays in view above it) and puts keyboard focus on its name, as opening a country does. A link
 * that also opens an event leaves the camera to the event.
 */
function useRegionArrival(region: Region, answered: boolean): void {
  const { map, selectedId } = useLiveMap();
  const setDetent = use(SheetDetentSetter);
  const framed = useRef(false);
  const { area } = region;
  useShowRegion(area);
  useEffect(() => {
    setDetent?.("medium");
    requestAnimationFrame(() => {
      document.querySelector<HTMLElement>(`[${REGION_HEADING}]`)?.focus();
    });
  }, [setDetent]);
  useEffect(() => {
    // After the answer, as a country waits for its overview: by then the sheet and its insets have settled.
    if (framed.current || map === undefined || !answered) {
      return undefined;
    }
    // Once: an event opened from the region and closed again leaves the camera where it is.
    if (selectedId !== undefined) {
      framed.current = true;
      return undefined;
    }
    // Marked when the move runs, not when it is queued: a cleanup that drops the queued move (React's
    // development double run) must leave the next run to frame it.
    return whenChromeRests(() => {
      framed.current = true;
      fitBox(map, areaBox(area), REGION_FIT);
    });
  }, [map, selectedId, area, answered]);
}

export { frameArea, useRegionArrival };
