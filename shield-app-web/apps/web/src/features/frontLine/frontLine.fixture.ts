import type { FeatureCollection } from "geojson";
import { vi } from "vite-plus/test";

import type { FrontWeek } from "@/domain/frontLine.ts";
import { parseFrontWeek } from "@/domain/frontLine.ts";

import { frontFeatures } from "./frontLayer.ts";
import type { FrontLine } from "./frontLineContext.ts";

/** Places on the map: the slider and the headline show only once there are some. */
const DRAWN: FeatureCollection = { type: "FeatureCollection", features: [] };

/** A parsed week, for tests: throws rather than hand a test `undefined`. */
function weekOf(body: unknown): FrontWeek {
  const parsed = parseFrontWeek(body);
  if (parsed === undefined) {
    throw new Error("fixture didn't parse");
  }
  return parsed;
}

/** The layer on, its places drawn, on day `day` of `week`. */
function frontValue(week: FrontWeek, day: number | undefined, setDay = vi.fn<(day: number) => void>()): FrontLine {
  return {
    week,
    places: DRAWN,
    loading: false,
    failed: false,
    notYet: false,
    retry: vi.fn<() => void>(),
    available: true,
    shown: true,
    toggle: vi.fn<() => void>(),
    stale: false,
    day,
    setDay,
  };
}

/** The place that moves to Russia on the fixture's last day (703448), with a name and a cell. */
const TO_RUSSIA_PLACE = 703_448;
const NAMED = "Berestky";
/** Its cell's corners, near Donetsk. */
const CELL = { west: 37.5, east: 37.6, south: 48, north: 48.1 } as const;

/** Cells for the place that moved to Russia only: the one that moved to Ukraine has none. */
const CELLS: FeatureCollection = {
  type: "FeatureCollection",
  features: [
    {
      type: "Feature",
      id: TO_RUSSIA_PLACE,
      properties: { name: NAMED },
      geometry: {
        type: "Polygon",
        coordinates: [
          [
            [CELL.west, CELL.south],
            [CELL.east, CELL.south],
            [CELL.east, CELL.north],
            [CELL.west, CELL.south],
          ],
        ],
      },
    },
  ],
};

/** The layer on, on the week's newest day, its places joined to `CELLS`: for the detail view. */
function detailFront(week: FrontWeek): FrontLine {
  return { ...frontValue(week, week.days.length - 1), places: frontFeatures(week, CELLS) };
}

export { CELL, DRAWN, NAMED, detailFront, frontValue, weekOf };
