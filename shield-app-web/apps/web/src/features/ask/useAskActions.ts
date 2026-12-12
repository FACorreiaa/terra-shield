import { useNavigate } from "@tanstack/react-router";
import { use, useCallback } from "react";

import { useLiveMap } from "@/app/shell/liveMapContext.ts";
import { SheetDetentSetter } from "@/app/shell/sheetDetents.ts";
import type { AskAction } from "@/domain/askTurn.ts";
import { fitBox } from "@/features/map/fitBox.ts";
import { mapInsets, whenChromeRests } from "@/features/map/mapInsets.ts";

/** An answer's framing: room around the box, never closer than a town. */
const ASK_FIT = { breathingRoom: 24, maxZoom: 12 } as const;
const BOX_SIDES = 4;
const ISO2_LENGTH = 2;

function numbers(value: unknown, count: number): number[] | undefined {
  return Array.isArray(value) && value.length === count && value.every((each) => typeof each === "number")
    ? value.map(Number)
    : undefined;
}

function finite(value: unknown): number | undefined {
  return typeof value === "number" && Number.isFinite(value) ? value : undefined;
}

/**
 * Applies an answer's client actions (docs/agent.md "Client actions"): the map moves, an event or a
 * country opens. Returns whether it did something; an unknown type or a malformed one does nothing.
 */
function useAskActions(): (action: AskAction) => boolean {
  const { map, select } = useLiveMap();
  const setDetent = use(SheetDetentSetter);
  const navigate = useNavigate();
  const move = useCallback(
    (camera: (shown: NonNullable<typeof map>) => void) => {
      if (map === undefined) {
        return false;
      }
      // On a phone the sheet comes down to half height so the map shows.
      setDetent?.("medium");
      whenChromeRests(() => {
        camera(map);
      });
      return true;
    },
    [map, setDetent],
  );
  return useCallback(
    (action: AskAction) => {
      if (action.type === "map.fit") {
        const box = numbers(action["bbox"], BOX_SIDES);
        const [west = 0, south = 0, east = 0, north = 0] = box ?? [];
        return (
          box !== undefined &&
          move((shown) => {
            fitBox(shown, { west, south, east, north }, ASK_FIT);
          })
        );
      }
      if (action.type === "map.flyTo") {
        const [lon, lat, zoom] = [finite(action["lon"]), finite(action["lat"]), finite(action["zoom"])];
        return (
          lon !== undefined &&
          lat !== undefined &&
          move((shown) => {
            shown.flyTo({ center: [lon, lat], ...(zoom === undefined ? {} : { zoom }), padding: mapInsets() });
          })
        );
      }
      if (action.type === "event.open" && typeof action["id"] === "string") {
        select(action["id"]);
        return true;
      }
      const { iso2 } = action;
      if (action.type === "country.open" && typeof iso2 === "string" && iso2.length === ISO2_LENGTH) {
        void navigate({ to: "/countries/$iso2", params: { iso2: iso2.toUpperCase() }, search: {} });
        return true;
      }
      return false;
    },
    [move, select, navigate],
  );
}

export { useAskActions };
