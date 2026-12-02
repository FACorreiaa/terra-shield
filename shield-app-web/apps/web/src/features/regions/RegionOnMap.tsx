import type { GeoJSONSource, Map as MapLibreMap } from "maplibre-gl";
import type { ReactElement } from "react";
import { useEffect } from "react";

import { REGION_SOURCE, regionFeatures, regionLayers } from "./regionLayer.ts";
import type { DrawMode } from "./regionOverlay.ts";
import { stopDrawing, useRegionOverlay } from "./regionOverlay.ts";
import { useRegionDraw } from "./useRegionDraw.ts";

/** The hazard layers go over the region: it is a place, they are the subject. */
const BELOW = "area-fill";

function addLayers(map: MapLibreMap): void {
  if (map.getSource(REGION_SOURCE) !== undefined) {
    return;
  }
  map.addSource(REGION_SOURCE, { type: "geojson", data: regionFeatures(undefined) });
  const below = map.getLayer(BELOW) === undefined ? undefined : BELOW;
  for (const layer of regionLayers()) {
    map.addLayer(layer, below);
  }
}

/** Escape ends a drawing before it reaches the app's own Escape (search, selection, country). */
function useEscapeCancels(drawing: boolean): void {
  useEffect(() => {
    if (!drawing) {
      return undefined;
    }
    const onKey = (event: KeyboardEvent): void => {
      if (event.key === "Escape") {
        event.stopPropagation();
        event.preventDefault();
        stopDrawing();
      }
    };
    globalThis.addEventListener("keydown", onKey, { capture: true });
    return () => {
      globalThis.removeEventListener("keydown", onKey, { capture: true });
    };
  }, [drawing]);
}

const HOW: Readonly<Record<DrawMode, ReactElement>> = {
  box: <>Drag across the map, or tap two opposite corners, to draw a box.</>,
  // Enter only where there is a keyboard to press it on: a fine pointer stands for one.
  polygon: (
    <>
      Tap to add corners. Tap the first corner<span className="hidden pointer-fine:inline">, or press Enter,</span> to
      close the shape.
    </>
  ),
};

const TOO_SMALL = "That area is too small. Draw a larger one.";

/** What to do, over the map while the sheet is down, with Cancel (Escape) beside it. */
function DrawingNotice({ mode, rejected }: { mode: DrawMode; rejected: boolean }): ReactElement {
  return (
    // Under the capsule on a phone (the sheet is down); above the attribution on a desktop, clear of the strip.
    <div className="pointer-events-none absolute inset-x-0 top-[calc(var(--map-inset-top,0px)+0.75rem)] z-10 flex justify-center px-16 lg:top-auto lg:bottom-16">
      <output className="pointer-events-auto flex max-w-md items-center gap-3 rounded-md bg-panel/95 py-1 pr-1 pl-3 text-meta text-ink shadow-lg ring-1 ring-hairline backdrop-blur">
        <span>{rejected ? TOO_SMALL : HOW[mode]}</span>
        <button
          type="button"
          onClick={stopDrawing}
          className="min-h-11 shrink-0 rounded-sm px-3 font-semibold text-accent hover:bg-ink/5 focus-visible:outline-2 focus-visible:outline-accent"
        >
          Cancel
        </button>
      </output>
    </div>
  );
}

/** The open region's outline on the map, and the drawing of a new one. */
function RegionOnMap({ map, styleEpoch }: { map: MapLibreMap; styleEpoch: number }): ReactElement | undefined {
  const { area, drawing } = useRegionOverlay();
  useEffect(() => {
    if (styleEpoch === 0) {
      return;
    }
    addLayers(map);
    void map.getSource<GeoJSONSource>(REGION_SOURCE)?.setData(regionFeatures(area));
  }, [map, styleEpoch, area]);
  useEffect(() => {
    const container = map.getContainer();
    container.toggleAttribute("data-drawing", drawing !== undefined);
  }, [map, drawing]);
  useEscapeCancels(drawing !== undefined);
  useRegionDraw(map, styleEpoch, drawing);
  return drawing === undefined ? undefined : <DrawingNotice mode={drawing.mode} rejected={drawing.rejected === true} />;
}

export { RegionOnMap };
