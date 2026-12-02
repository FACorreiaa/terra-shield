import { useNavigate } from "@tanstack/react-router";
import { use, useCallback, useEffect, useRef, useState } from "react";

import { useLiveMap } from "@/app/shell/liveMapContext.ts";
import { SheetDetentSetter } from "@/app/shell/sheetDetents.ts";
import type { EventQuery } from "@/domain/filters.ts";
import type { Region, RegionArea } from "@/domain/regions.ts";
import { DEFAULT_FILTERS, DEFAULT_PREFS, filtersOf, filtersQuery, regionName } from "@/domain/regions.ts";

import type { AreaWay } from "./regionOverlay.ts";
import { startDrawing, stopDrawing, useRegionOverlay, useShowRegion } from "./regionOverlay.ts";
import { addRegion } from "./regionStore.ts";
import { frameArea } from "./useRegionArrival.ts";

interface RegionDraft {
  way: AreaWay;
  area: RegionArea | undefined;
  name: string;
  query: EventQuery;
  drawing: boolean;
  onWay: (way: AreaWay) => void;
  onName: (name: string) => void;
  onQuery: (query: EventQuery) => void;
  onCountry: (area: RegionArea, name: string) => void;
  onDraw: () => void;
  /** Saves and opens the region; false when there is no area or name yet, or 25 are saved. */
  save: () => boolean;
}

/** While drawing the sheet goes down out of the way, and comes back to half height after. */
function useDrawingDetent(drawing: boolean): void {
  const setDetent = use(SheetDetentSetter);
  const was = useRef(drawing);
  useEffect(() => {
    if (drawing !== was.current) {
      setDetent?.(drawing ? "peek" : "medium");
    }
    was.current = drawing;
  }, [drawing, setDetent]);
  // Leaving the page ends a drawing.
  useEffect(() => stopDrawing, []);
}

/** A random id; `crypto.randomUUID` exists only on secure pages (HTTPS, localhost). */
function newId(): string {
  if (typeof crypto.randomUUID === "function") {
    return crypto.randomUUID();
  }
  const HEX = 16;
  const BYTES = 16;
  return Array.from(crypto.getRandomValues(new Uint8Array(BYTES)), (byte) => byte.toString(HEX).padStart(2, "0")).join(
    "",
  );
}

/**
 * The name, filled from the country picked while the person hasn't typed one of their own: a later
 * country replaces a name that came from the earlier one.
 */
function useAutoName(): [string, (name: string) => void, (country: string) => void] {
  const [name, setName] = useState("");
  const auto = useRef("");
  const fromCountry = useCallback((country: string) => {
    setName((current) => {
      if (current.trim() !== "" && current !== auto.current) {
        return current;
      }
      auto.current = country;
      return country;
    });
  }, []);
  return [name, setName, fromCountry];
}

/** A new region being made: its area, name and filters, and saving it. */
function useRegionDraft(): RegionDraft {
  const [way, setWay] = useState<AreaWay>("country");
  // Another way ends a drawing in progress; each way keeps its own area, and Save takes the shown one.
  const onWay = useCallback((next: AreaWay) => {
    stopDrawing();
    setWay(next);
  }, []);
  const [areas, setAreas] = useState<Partial<Record<AreaWay, RegionArea>>>({});
  const area = areas[way];
  const [name, setName, nameFromCountry] = useAutoName();
  const [query, setQuery] = useState(() => filtersQuery(DEFAULT_FILTERS));
  const { map } = useLiveMap();
  const drawing = useRegionOverlay().drawing !== undefined;
  useDrawingDetent(drawing);
  useShowRegion(area);
  const onCountry = useCallback(
    (chosen: RegionArea, country: string) => {
      setAreas((was) => ({ ...was, country: chosen }));
      nameFromCountry(country);
      if (map !== undefined) {
        frameArea(map, chosen);
      }
    },
    [map, nameFromCountry],
  );
  const onDraw = useCallback(() => {
    if (way !== "country") {
      startDrawing(way, (drawn) => {
        setAreas((was) => ({ ...was, [way]: drawn }));
        stopDrawing();
        // The sheet comes back up: the shape is framed above it once it has.
        if (map !== undefined) {
          frameArea(map, drawn);
        }
      });
    }
  }, [way, map]);
  const navigate = useNavigate();
  const save = useCallback(() => {
    const named = regionName(name);
    if (area === undefined || named === undefined) {
      return false;
    }
    const region: Region = {
      id: newId(),
      name: named,
      area,
      filters: filtersOf(query),
      prefs: DEFAULT_PREFS,
      createdAt: new Date().toISOString(),
    };
    if (!addRegion(region)) {
      return false;
    }
    void navigate({ to: "/saved/$regionId", params: { regionId: region.id }, search: {}, replace: true });
    return true;
  }, [area, name, query, navigate]);
  return {
    way,
    area,
    name,
    query,
    drawing,
    onWay,
    onName: setName,
    onQuery: setQuery,
    onCountry,
    onDraw,
    save,
  };
}

export type { RegionDraft };
export { useRegionDraft };
