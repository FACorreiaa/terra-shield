import type { Page } from "@playwright/test";

/**
 * Front line changes (Ukraine) for the e2e tests: VIINA listed in `/v1/sources`, a week of three
 * published days, and a shapes file with four small squares near Donetsk. The ids are shaped like
 * GeoNames ids; places and statuses are made up.
 */

const HOUR_MS = 3_600_000;
const SHAPES_PATH = "/v1/front-line/shapes/3f9ac1.geojson";

function hoursFromNow(hours: number): string {
  return new Date(Date.now() + hours * HOUR_MS).toISOString();
}

/** A UTC day `days` before today, as YYYY-MM-DD. */
function daysAgo(days: number): string {
  return new Date(Date.now() - days * 24 * HOUR_MS).toISOString().slice(0, 10);
}

function viina(stale: boolean): Record<string, unknown> {
  return {
    id: "viina",
    name: "VIINA (Georgetown University)",
    url: "https://github.com/zhukovyuri/VIINA",
    license: "ODbL 1.0",
    attribution: "VIINA",
    pollIntervalSeconds: 21_600,
    enabled: true,
    lastSuccessAt: hoursFromNow(-1),
    stale,
  };
}

function week(): Record<string, unknown> {
  return {
    version: "20261216053606977543",
    newestDate: daysAgo(1),
    basis: "A place changed hands when both DeepStateMap and UAControlMap, as coded by VIINA, moved it.",
    updatedAt: hoursFromNow(-1),
    attribution: {
      notice: "Contains information from VIINA, which is made available here under the Open Database License (ODbL).",
      licenseUrl: "https://opendatacommons.org/licenses/odbl/1-0/",
      citation: "Zhukov, Yuri and Natalie Ayers (2023). VIINA 2.0. Georgetown University.",
      sourceUrl: "https://github.com/zhukovyuri/VIINA",
      uses: "Built from DeepStateMap and UAControlMap",
      namesCredit: "Place names: GeoNames (CC BY 4.0)",
    },
    shapes: SHAPES_PATH,
    days: [
      { date: daysAgo(3), toRussia: [], toUkraine: [], areaKm2: { toRussia: 0, toUkraine: 0 } },
      { date: daysAgo(2), toRussia: [], toUkraine: [], areaKm2: { toRussia: 0, toUkraine: 0 } },
      { date: daysAgo(1), toRussia: [703_448], toUkraine: [704_508], areaKm2: { toRussia: 41.3, toUkraine: 12 } },
    ],
    holds: { "703448": "UCR", "709717": "RRR", "704508": "RRU", "712451": "CCC" },
  };
}

function square(id: number, west: number): Record<string, unknown> {
  const south = 48;
  const size = 0.1;
  return {
    type: "Feature",
    id,
    properties: { name: `Place ${id}` },
    geometry: {
      type: "Polygon",
      coordinates: [
        [
          [west, south],
          [west + size, south],
          [west + size, south + size],
          [west, south + size],
          [west, south],
        ],
      ],
    },
  };
}

const SHAPES = {
  type: "FeatureCollection",
  features: [square(703_448, 37.5), square(709_717, 37.6), square(704_508, 37.7), square(712_451, 37.8)],
};

interface FrontServed {
  weeks: number;
  shapes: number;
}

interface FrontOptions {
  /** `listed`: VIINA in `/v1/sources` (the switch shows only then). */
  listed?: boolean;
  stale?: boolean;
  /** The week's answer: the week, not loaded yet (404 front_line_unavailable), or a failure. */
  answer?: "week" | "notYet" | "fails";
  /** `never`: the cells file never arrives, so the layer stays loading. */
  cells?: "served" | "never";
}

/** Routes `/v1/sources`, `/v1/front-line` and its shapes, and counts the layer's requests. */
async function serveFront(page: Page, options: FrontOptions = {}): Promise<FrontServed> {
  const { listed = true, stale = false, answer = "week", cells = "served" } = options;
  const served: FrontServed = { weeks: 0, shapes: 0 };
  await page.route("**/v1/sources", (route) => route.fulfill({ json: { sources: listed ? [viina(stale)] : [] } }));
  await page.route("**/v1/front-line", (route) => {
    served.weeks += 1;
    if (answer === "notYet") {
      return route.fulfill({ status: 404, json: { error: "Not loaded yet", code: "front_line_unavailable" } });
    }
    if (answer === "fails") {
      return route.fulfill({ status: 503, json: { error: "unavailable" } });
    }
    return route.fulfill({ json: week() });
  });
  await page.route(`**${SHAPES_PATH}`, async (route) => {
    served.shapes += 1;
    if (cells === "served") {
      await route.fulfill({ json: SHAPES });
    }
    // Otherwise left unanswered: the request stays pending.
  });
  return served;
}

export type { FrontServed };
export { daysAgo, serveFront };
