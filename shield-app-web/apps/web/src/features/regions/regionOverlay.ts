import { useEffect, useSyncExternalStore } from "react";

import type { RegionArea } from "@/domain/regions.ts";

/** A box is dragged (or tapped corner to corner); a shape is tapped point by point. */
type DrawMode = "box" | "polygon";

/** How a region's area is chosen: a country, or drawn. */
type AreaWay = "country" | DrawMode;

interface Drawing {
  mode: DrawMode;
  onDone: (area: RegionArea) => void;
  /** The last shape was too small to be an area, and was dropped. */
  rejected?: boolean;
}

/** What the map shows for regions: the open or chosen region's outline, and a drawing in progress. */
interface RegionOverlay {
  area: RegionArea | undefined;
  drawing: Drawing | undefined;
}

const NOTHING: RegionOverlay = { area: undefined, drawing: undefined };
let overlay: RegionOverlay = NOTHING;
const listeners = new Set<() => void>();

function set(next: Partial<RegionOverlay>): void {
  overlay = { ...overlay, ...next };
  for (const listener of listeners) {
    listener();
  }
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

function current(): RegionOverlay {
  return overlay;
}

function useRegionOverlay(): RegionOverlay {
  return useSyncExternalStore(subscribe, current, () => NOTHING);
}

/** Outlines the area on the map while the caller is mounted. */
function useShowRegion(area: RegionArea | undefined): void {
  useEffect(() => {
    set({ area });
    return () => {
      set({ area: undefined });
    };
  }, [area]);
}

/** Starts drawing on the map; the map calls `onDone` with the shape once it is closed. */
function startDrawing(mode: DrawMode, onDone: (area: RegionArea) => void): void {
  set({ drawing: { mode, onDone } });
}

/** The shape just closed was too small: the drawing goes on, and the notice says so. */
function rejectDrawing(): void {
  if (overlay.drawing !== undefined) {
    set({ drawing: { ...overlay.drawing, rejected: true } });
  }
}

function stopDrawing(): void {
  set({ drawing: undefined });
}

export type { AreaWay, DrawMode, Drawing, RegionOverlay };
export { rejectDrawing, startDrawing, stopDrawing, useRegionOverlay, useShowRegion };
