import type { FeatureCollection } from "geojson";
import type { GeoJSONSource, Map as MapLibreMap } from "maplibre-gl";
import { useEffect, useEffectEvent, useMemo } from "react";

import { frontHit } from "./frontHit.ts";
import type { FrontCanvas } from "./frontLayer.ts";
import { drawFront, FRONT_CLICK_LAYERS, FRONT_SOURCE, showDay } from "./frontLayer.ts";

interface FrontOnMapProps {
  map: MapLibreMap;
  /** Bumped each time the style (re)loads: the layers are added again. */
  styleEpoch: number;
  /** The week's places joined to their cells: none while the layer is off, hidden by Replay, or loading. */
  places: FeatureCollection | undefined;
  day: number | undefined;
  /** The chosen day's date: a press on a place that changed hands opens it. None while the layer is off. */
  date: string | undefined;
  onOpen: (date: string) => void;
}

/** The part of a MapLibre map the layer uses, so the drawing itself is tested without one. */
function frontCanvas(map: MapLibreMap): FrontCanvas {
  return {
    getSource: (id) => map.getSource(id),
    addSource: (id, source) => map.addSource(id, source),
    hasImage: (id) => map.hasImage(id),
    addImage: (id, image, options) => {
      map.addImage(id, image, options);
    },
    getLayer: (id) => map.getLayer(id),
    addLayer: (layer, before) => map.addLayer(layer, before),
    setFilter: (id, filter) => {
      map.setFilter(id, filter);
    },
    setData: (data) => map.getSource<GeoJSONSource>(FRONT_SOURCE)?.setData(data),
  };
}

/** A press on a place that changed hands on the chosen day opens that day; the canvas only, not the cluster buttons over it. */
function useFrontInput(map: MapLibreMap, date: string | undefined, onOpen: (date: string) => void): void {
  const pressed = useEffectEvent((at: readonly [number, number]) => {
    if (date !== undefined && frontHit(map, at)) {
      onOpen(date);
    }
  });
  useEffect(() => {
    const canvas = map.getCanvas();
    const click = map.on("click", (event) => {
      // A region being drawn takes the map's taps (`data-drawing`, RegionOnMap).
      const drawing = Object.hasOwn(map.getContainer().dataset, "drawing");
      if (event.originalEvent.target === canvas && !drawing) {
        pressed([event.point.x, event.point.y]);
      }
    });
    const hovers = FRONT_CLICK_LAYERS.flatMap((layer) => [
      map.on("mouseenter", layer, () => {
        canvas.style.cursor = "pointer";
      }),
      map.on("mouseleave", layer, () => {
        canvas.style.cursor = "";
      }),
    ]);
    return () => {
      click.unsubscribe();
      for (const hover of hovers) {
        hover.unsubscribe();
      }
    };
  }, [map]);
}

/**
 * Front line changes (Ukraine) on the canvas: the week's places, coloured for the chosen day.
 * Renders nothing itself; the map draws it. New data only when the places or the style change; the
 * slider only swaps filters.
 */
function FrontOnMap({ map, styleEpoch, places, day, date, onOpen }: FrontOnMapProps): undefined {
  useFrontInput(map, date, onOpen);
  const canvas = useMemo(() => frontCanvas(map), [map]);
  // The day as it is now, without redrawing the places each time it moves.
  const draw = useEffectEvent((into: FrontCanvas, what: FeatureCollection | undefined) => {
    drawFront(into, { places: what, day, ratio: Math.max(1, Math.round(globalThis.devicePixelRatio)) });
  });
  useEffect(() => {
    if (styleEpoch === 0) {
      return;
    }
    try {
      draw(canvas, places);
    } catch {
      // A style swapped mid-way (the basemap's fallback) throws; its new epoch draws again, adding what is missing.
    }
  }, [canvas, styleEpoch, places]);

  useEffect(() => {
    if (styleEpoch === 0 || day === undefined) {
      return;
    }
    try {
      showDay(canvas, day);
    } catch {
      // As above: the next style's epoch sets them again.
    }
  }, [canvas, styleEpoch, day]);
  return undefined;
}

export { FrontOnMap };
