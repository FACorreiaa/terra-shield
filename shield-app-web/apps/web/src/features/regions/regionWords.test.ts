import { describe, expect, it } from "vite-plus/test";

import { DEFAULT_FILTERS } from "@/domain/regions.ts";

import { areaWords, cardCounts, filterWords, regionCells } from "./regionWords.ts";

const SUMMARY = {
  active: 4,
  severePlus: 1,
  warnings: 2,
  isLowerBound: false,
  highest: "severe",
  latest: undefined,
} as const;

describe(cardCounts, () => {
  it("reads as DESIGN.md §10.4 writes it, with dashes until the answer", () => {
    expect(cardCounts(SUMMARY)).toBe("Active: 4 · Severe+: 1");
    expect(cardCounts({ ...SUMMARY, isLowerBound: true })).toBe("Active: 4+ · Severe+: 1+");
    expect(cardCounts(undefined)).toBe("Active: – · Severe+: –");
  });
});

describe(regionCells, () => {
  it("is a country's strip: active, severe and up, official warnings", () => {
    expect(regionCells(SUMMARY).map((cell) => `${cell.value} ${cell.label}`)).toStrictEqual([
      "4 Active",
      "1 Severe+",
      "2 Official warnings",
    ]);
  });
});

describe(areaWords, () => {
  it("names a country, and says how a shape was drawn", () => {
    expect(areaWords({ kind: "country", iso2: "PT", box: { west: -10, south: 36, east: -6, north: 42 } })).toBe(
      "Portugal",
    );
    expect(areaWords({ kind: "box", box: { west: -10, south: 36, east: -6, north: 42 } })).toBe("Drawn box");
  });
});

describe(filterWords, () => {
  it("says the defaults in one line", () => {
    expect(filterWords(DEFAULT_FILTERS)).toBe("Observed, Official warning · Moderate and up · All hazard types");
  });
});
