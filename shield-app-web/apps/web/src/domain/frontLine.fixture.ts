/**
 * A `GET /v1/front-line` answer in the shape the backend settled on 2026-12-19
 * (docs/superpowers/plans/2026-12-19-front-line-changes-web.md), basis A (spec §6.0): changes are place
 * ids where DeepStateMap and UAControlMap both moved. Three published days, four places.
 * The ids are shaped like GeoNames ids; places and statuses are made up for the tests.
 *
 * Place 703448 goes U → C → R (one map moved on day 1, the second on day 2); 709717 is held by Russia all week; 704508 goes R → U on day 2;
 * 712451 stays contested.
 */
/** Moves to Russia on the last day. */
const TO_RUSSIA_PLACE = 703_448;
/** Held by Russia all week. */
const HELD_PLACE = 709_717;
/** Moves to Ukraine on the last day. */
const TO_UKRAINE_PLACE = 704_508;

const fixtureBody = {
  version: "20261216053606977543",
  newestDate: "2026-12-15",
  basis: "A place changed hands when both DeepStateMap and UAControlMap, as coded by VIINA, moved it.",
  attribution: {
    notice: "Contains information from VIINA, which is made available here under the Open Database License (ODbL).",
    licenseUrl: "https://opendatacommons.org/licenses/odbl/1-0/",
    citation:
      "Zhukov, Yuri and Natalie Ayers (2023). VIINA 2.0: Violent Incident Information from News Articles on the 2022 Russian Invasion of Ukraine. Washington, DC: Georgetown University.",
    sourceUrl: "https://github.com/zhukovyuri/VIINA",
    uses: "Built from DeepStateMap and UAControlMap",
    namesCredit: "Place names: GeoNames (CC BY 4.0)",
  },
  shapes: "/v1/front-line/shapes/3f9ac1.geojson",
  days: [
    {
      date: "2026-12-13",
      toRussia: [],
      toUkraine: [],
      areaKm2: { toRussia: 0, toUkraine: 0 },
    },
    {
      date: "2026-12-14",
      toRussia: [],
      toUkraine: [],
      areaKm2: { toRussia: 0, toUkraine: 0 },
    },
    {
      date: "2026-12-15",
      toRussia: [TO_RUSSIA_PLACE],
      toUkraine: [TO_UKRAINE_PLACE],
      areaKm2: { toRussia: 41.3, toUkraine: 12 },
    },
  ],
  holds: { "703448": "UCR", "709717": "RRR", "704508": "RRU", "712451": "CCC" },
} as const;

/** The fixture cell's corners, near Donetsk. */
const WEST = 37;
const EAST = 37.1;
const SOUTH = 48;
const NORTH = 48.1;

/** The cells file for the fixture: one cell, for the place held by Russia all week (709717). */
const fixtureCells = {
  type: "FeatureCollection",
  features: [
    {
      type: "Feature",
      id: HELD_PLACE,
      properties: { name: "Held" },
      geometry: {
        type: "Polygon",
        coordinates: [
          [
            [WEST, SOUTH],
            [EAST, SOUTH],
            [EAST, NORTH],
            [WEST, SOUTH],
          ],
        ],
      },
    },
  ],
} as const;

export { fixtureBody, fixtureCells };
