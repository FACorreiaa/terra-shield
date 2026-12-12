import { useNavigate } from "@tanstack/react-router";
import type { Map as MapLibreMap } from "maplibre-gl";
import { use, useCallback, useMemo } from "react";

import { useLiveMap } from "@/app/shell/liveMapContext.ts";
import { SheetDetentSetter } from "@/app/shell/sheetDetents.ts";
import type { AskAction, AskEffect } from "@/domain/askTurn.ts";
import { useFlightsLayer } from "@/features/flights/flightsContext.ts";
import { fitBox } from "@/features/map/fitBox.ts";
import { mapInsets, whenChromeRests } from "@/features/map/mapInsets.ts";

import { applyFilters, applyHighlight, applyLayer } from "./askActionHandlers.ts";

/** An answer's framing: room around the box, never closer than a town. */
const ASK_FIT = { breathingRoom: 24, maxZoom: 12 } as const;
const BOX_SIDES = 4;
const ISO2_LENGTH = 2;
const MOVED: AskEffect = { kind: "moved" };

type Handler = (action: AskAction) => AskEffect | undefined;

function numbers(value: unknown, count: number): number[] | undefined {
  return Array.isArray(value) && value.length === count && value.every((each) => typeof each === "number")
    ? value.map(Number)
    : undefined;
}

function finite(value: unknown): number | undefined {
  return typeof value === "number" && Number.isFinite(value) ? value : undefined;
}

function fit(action: AskAction): ((map: MapLibreMap) => void) | undefined {
  const box = numbers(action["bbox"], BOX_SIDES);
  if (box === undefined) {
    return undefined;
  }
  const [west = 0, south = 0, east = 0, north = 0] = box;
  return (map) => {
    fitBox(map, { west, south, east, north }, ASK_FIT);
  };
}

function flyTo(action: AskAction): ((map: MapLibreMap) => void) | undefined {
  const [lon, lat, zoom] = [finite(action["lon"]), finite(action["lat"]), finite(action["zoom"])];
  if (lon === undefined || lat === undefined) {
    return undefined;
  }
  return (map) => {
    map.flyTo({ center: [lon, lat], ...(zoom === undefined ? {} : { zoom }), padding: mapInsets() });
  };
}

/** Moves the camera once the phone's sheet is down at half height, so the map shows. */
function useCamera(): (camera: ((map: MapLibreMap) => void) | undefined) => AskEffect | undefined {
  const { map } = useLiveMap();
  const setDetent = use(SheetDetentSetter);
  return useCallback(
    (camera) => {
      if (map === undefined || camera === undefined) {
        return undefined;
      }
      setDetent?.("medium");
      whenChromeRests(() => {
        camera(map);
      });
      return MOVED;
    },
    [map, setDetent],
  );
}

/**
 * Applies an answer's client actions (docs/agent.md "Client actions") and says what each did, for the
 * turn to record; an unknown type or a malformed one does nothing.
 */
function useAskActions(): (action: AskAction) => AskEffect | undefined {
  const { select } = useLiveMap();
  const setDetent = use(SheetDetentSetter);
  const navigate = useNavigate();
  const { set: setFlights } = useFlightsLayer();
  const camera = useCamera();
  const handlers = useMemo<Readonly<Record<string, Handler>>>(
    () => ({
      "map.fit": (action) => camera(fit(action)),
      "map.flyTo": (action) => camera(flyTo(action)),
      "event.open": ({ id }) => {
        if (typeof id !== "string") {
          return undefined;
        }
        select(id);
        return MOVED;
      },
      "country.open": ({ iso2 }) => {
        if (typeof iso2 !== "string" || iso2.length !== ISO2_LENGTH) {
          return undefined;
        }
        // Stacked over the conversation, which keeps answering underneath (DESIGN.md §10.9).
        void navigate({ to: "/ask", search: (previous) => ({ ...previous, country: iso2.toUpperCase() }) });
        return MOVED;
      },
      "filters.set": applyFilters,
      "layer.set": (action) => applyLayer(action, setFlights),
      "events.highlight": (action) => {
        const effect = applyHighlight(action);
        if (effect !== undefined) {
          // On a phone the ring is under the sheet at full height.
          setDetent?.("medium");
        }
        return effect;
      },
    }),
    [camera, select, navigate, setFlights, setDetent],
  );
  return useCallback((action: AskAction) => handlers[action.type]?.(action), [handlers]);
}

export { useAskActions };
