/**
 * A `GET /v1/front-line` answer in the shape proposed to the backend on 2026-12-19
 * (docs/superpowers/plans/2026-12-19-front-line-changes-web.md). Three published days, four places.
 * The ids are GeoNames ids of real places in Donetsk oblast; the statuses are made up for the tests.
 *
 * Place 703448 goes U → C → R; 709717 is held by Russia all week; 704508 goes R → U on day 2;
 * 712451 stays contested.
 */
const fixtureBody = {
  attribution: {
    notice: "Contains information from VIINA, which is made available here under the Open Database License (ODbL).",
    licenseUrl: "https://opendatacommons.org/licenses/odbl/1-0/",
    citation:
      "Zhukov, Yuri and Natalie Ayers (2023). VIINA 2.0: Violent Incident Information from News Articles on the 2022 Russian Invasion of Ukraine. Washington, DC: Georgetown University.",
    sourceUrl: "https://github.com/zhukovyuri/VIINA",
  },
  shapes: "/v1/front-line/shapes/3f9ac1.geojson",
  days: [
    {
      date: "2026-12-13",
      version: "2026-12-14",
      toRussia: [],
      toUkraine: [],
      nowContested: [],
      areaKm2: { toRussia: 0, toUkraine: 0 },
    },
    {
      date: "2026-12-14",
      version: "2026-12-15",
      toRussia: [],
      toUkraine: [],
      nowContested: [{ id: 703_448, agree: 3, of: 5 }],
      areaKm2: { toRussia: 0, toUkraine: 0 },
    },
    {
      date: "2026-12-15",
      version: "2026-12-16",
      toRussia: [{ id: 703_448, agree: 4, of: 5 }],
      toUkraine: [{ id: 704_508, agree: 3, of: 4 }],
      nowContested: [],
      areaKm2: { toRussia: 41.3, toUkraine: 12 },
    },
  ],
  holds: { "703448": "UCR", "709717": "RRR", "704508": "RRU", "712451": "CCC" },
} as const;

export { fixtureBody };
