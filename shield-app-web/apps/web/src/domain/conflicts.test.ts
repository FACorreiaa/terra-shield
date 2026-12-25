import type { EventCluster } from "@shield/api-client";
import { describe, expect, it } from "vite-plus/test";

import { conflictCount, conflictDeathLines, conflictHeadline, conflictSectionNote } from "./conflicts.ts";
import { makeEvent } from "./testEvents.ts";

function cluster(count: number): EventCluster {
  return {
    centroid: { longitude: 30, latitude: 15 },
    count,
    maxSeverity: "severe",
    types: { conflict: count },
    severities: { severe: count },
    statuses: {},
    activeSeverities: {},
    bbox: [29, 14, 31, 16],
  };
}

const TWO = [makeEvent({ id: "a", type: "conflict" }), makeEvent({ id: "b", type: "conflict" })];

describe(conflictCount, () => {
  it("counts the listed events and every cluster's members", () => {
    expect(conflictCount({ events: TWO, clusters: [cluster(7), cluster(3)] })).toBe(12);
  });
});

describe(conflictHeadline, () => {
  it("says how many are in view, in the apps' words", () => {
    expect(conflictHeadline({ list: { events: TWO, clusters: [cluster(7)], truncated: false }, failed: false })).toBe(
      "Armed conflicts, past 90 days · 9 in this view",
    );
  });

  it("says none, and asks to zoom in when the answer was cut off", () => {
    expect(conflictHeadline({ list: { events: [], clusters: [], truncated: false }, failed: false })).toBe(
      "Armed conflicts, past 90 days · none in this view",
    );
    expect(conflictHeadline({ list: { events: TWO, clusters: [], truncated: true }, failed: false })).toBe(
      "Armed conflicts, past 90 days · 2 in this view · zoom in for all",
    );
  });

  it("claims nothing about the place while UCDP has never been read", () => {
    const empty = { events: [], clusters: [], truncated: false };
    expect(conflictHeadline({ list: empty, failed: false, noData: true })).toBe("Armed conflicts · no data yet");
    expect(conflictHeadline({ list: { ...empty, events: TWO }, failed: false, noData: true })).toBe(
      "Armed conflicts, past 90 days · 2 in this view",
    );
  });

  it("says loading before the first answer, and when it didn't load", () => {
    expect(conflictHeadline({ list: undefined, failed: false })).toBe("Armed conflicts · loading…");
    expect(conflictHeadline({ list: { events: TWO, clusters: [], truncated: false }, failed: true })).toBe(
      "Armed conflicts didn’t load",
    );
  });
});

function placed(deaths: number): string[] {
  return conflictDeathLines({ placed: deaths, unplaced: [] });
}

describe(conflictDeathLines, () => {
  const UA = { iso2: "UA", deaths: 15_506 };

  it("says nothing without a total, or with no deaths", () => {
    expect(conflictDeathLines(undefined)).toStrictEqual([]);
    expect(conflictDeathLines({ placed: 0, unplaced: [] })).toStrictEqual([]);
  });

  it("rounds an estimate, and says it is of mapped places", () => {
    expect(placed(1)).toStrictEqual(["About 1 death at mapped places"]);
    expect(placed(57)).toStrictEqual(["About 57 deaths at mapped places"]);
    expect(placed(544)).toStrictEqual(["About 540 deaths at mapped places"]);
    expect(placed(1196)).toStrictEqual(["About 1,200 deaths at mapped places"]);
    expect(placed(15_409)).toStrictEqual(["About 15,400 deaths at mapped places"]);
  });

  it("keeps deaths with no exact place apart, by where they were", () => {
    expect(conflictDeathLines({ placed: 1196, unplaced: [UA] })).toStrictEqual([
      "About 1,200 deaths at mapped places",
      "About 15,500 more in Ukraine with no exact place",
    ]);
    expect(conflictDeathLines({ placed: 0, unplaced: [UA] })).toStrictEqual([
      "About 15,500 deaths in Ukraine with no exact place",
    ]);
  });

  it("says whose losses they are when the server names the forces", () => {
    const all = { ...UA, forces: { country: "Russia", deaths: 15_506 } };
    expect(conflictDeathLines({ placed: 1196, unplaced: [all] })).toStrictEqual([
      "About 1,200 deaths at mapped places",
      "About 15,500 more in Ukraine with no exact place, all documented losses of Russia’s forces",
    ]);
    const most = { ...UA, forces: { country: "Russia", deaths: 15_000 } };
    expect(conflictDeathLines({ placed: 0, unplaced: [most] })).toStrictEqual([
      "About 15,500 deaths in Ukraine with no exact place, mostly documented losses of Russia’s forces",
    ]);
    expect(conflictDeathLines({ placed: 0, unplaced: [all, { iso2: "SD", deaths: 28 }] })).toStrictEqual([
      "About 15,500 deaths with no exact place, mostly documented losses of Russia’s forces in Ukraine",
    ]);
    // Most of Ukraine's, but not most of the line's.
    const half = { ...UA, forces: { country: "Russia", deaths: 8000 } };
    expect(conflictDeathLines({ placed: 0, unplaced: [half, { iso2: "SD", deaths: 4000 }] })).toStrictEqual([
      "About 19,500 deaths with no exact place, mostly in Ukraine",
    ]);
  });

  it("names the country that holds most of them, or counts the countries", () => {
    expect(conflictDeathLines({ placed: 0, unplaced: [UA, { iso2: "SD", deaths: 28 }] })).toStrictEqual([
      "About 15,500 deaths with no exact place, mostly in Ukraine",
    ]);
    expect(
      conflictDeathLines({
        placed: 5,
        unplaced: [
          { iso2: "SD", deaths: 28 },
          { iso2: "ML", deaths: 28 },
        ],
      }),
    ).toStrictEqual(["About 5 deaths at mapped places", "About 56 more in 2 countries with no exact place"]);
  });
});

describe(conflictSectionNote, () => {
  it("says what the data are, and how many the map grouped", () => {
    expect(conflictSectionNote(0)).toBe("Monthly research estimates (UCDP), not live reports.");
    expect(conflictSectionNote(14)).toBe(
      "Monthly research estimates (UCDP). 14 more grouped on the map; zoom in to list them.",
    );
  });
});
