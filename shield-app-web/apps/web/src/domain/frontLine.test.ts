import { describe, expect, it } from "vite-plus/test";

import { fixtureBody } from "./frontLine.fixture.ts";
import type { FrontDay, FrontWeek } from "./frontLine.ts";
import {
  FRONT_AREA_NOTE,
  FRONT_FIXED_LINE,
  FRONT_REVISION_NOTE,
  FRONT_SOURCE_LINE,
  ageLine,
  agreementWords,
  areaWords,
  changeCodes,
  dayLabel,
  headline,
  holdOn,
  parseFrontWeek,
} from "./frontLine.ts";

function parsed(body: unknown = fixtureBody): FrontWeek {
  const week = parseFrontWeek(body);
  if (week === undefined) {
    throw new Error("fixture didn't parse");
  }
  return week;
}

function places(count: number): { id: number; agree: number; of: number }[] {
  return Array.from({ length: count }, (_unused, index) => ({ id: index + 1, agree: 5, of: 5 }));
}

function day(counts: { toRussia: number; toUkraine: number; nowContested: number }, date: string): FrontDay {
  return {
    date,
    version: date,
    changes: {
      toRussia: places(counts.toRussia),
      toUkraine: places(counts.toUkraine),
      nowContested: places(counts.nowContested),
    },
    areaKm2: { toRussia: 0, toUkraine: 0 },
  };
}

function weekEnding(date: string): FrontWeek {
  return { ...parsed(), days: [day({ toRussia: 0, toUkraine: 0, nowContested: 0 }, date)] };
}

describe(dayLabel, () => {
  it("reads the published date, whatever the zone", () => {
    // vite.config.ts runs every test in America/St_Johns (UTC−3:30): a local-time format would say 14 Dec.
    expect(new Date(2026, 11, 15).getTimezoneOffset()).not.toBe(0);
    expect(dayLabel("2026-12-15")).toBe("15 Dec");
    expect(dayLabel("2027-01-01")).toBe("1 Jan");
  });
});

describe(headline, () => {
  it("counts places in both directions, contested apart", () => {
    expect(headline(day({ toRussia: 5, toUkraine: 2, nowContested: 3 }, "2026-12-15"))).toStrictEqual({
      title: "7 places changed hands",
      detail: "5 to Russia · 2 to Ukraine · 3 now contested · as of 15 Dec, VIINA",
    });
  });

  it("says one place in the singular and leaves out the parts that are zero", () => {
    expect(headline(day({ toRussia: 1, toUkraine: 0, nowContested: 0 }, "2026-12-15"))).toStrictEqual({
      title: "1 place changed hands",
      detail: "1 to Russia · as of 15 Dec, VIINA",
    });
  });

  it("says no places changed hands, never that it was quiet", () => {
    expect(headline(day({ toRussia: 0, toUkraine: 0, nowContested: 0 }, "2026-12-15"))).toStrictEqual({
      title: "No places changed hands · as of 15 Dec, VIINA",
      detail: undefined,
    });
    expect(headline(day({ toRussia: 0, toUkraine: 0, nowContested: 2 }, "2026-12-15"))).toStrictEqual({
      title: "No places changed hands",
      detail: "2 now contested · as of 15 Dec, VIINA",
    });
  });
});

describe(areaWords, () => {
  it("rounds to 10 km² and never shows a bare small number", () => {
    expect(areaWords(0)).toBeUndefined();
    expect(areaWords(4.2)).toBe("under 10 km²");
    expect(areaWords(14.9)).toBe("≈ 10 km²");
    expect(areaWords(41.3)).toBe("≈ 40 km²");
    expect(areaWords(1234)).toBe("≈ 1,230 km²");
  });
});

describe(agreementWords, () => {
  it("counts the sources that agree out of those with a value", () => {
    expect(agreementWords({ id: 1, agree: 4, of: 5 })).toBe("4 of 5 sources");
    expect(agreementWords({ id: 1, agree: 1, of: 1 })).toBe("1 of 1 source");
  });
});

describe(parseFrontWeek, () => {
  it("reads the fixture", () => {
    const week = parsed();
    expect(week.days.map((each) => each.date)).toStrictEqual(["2026-12-13", "2026-12-14", "2026-12-15"]);
    expect(week.shapesUrl).toBe("/v1/front-line/shapes/3f9ac1.geojson");
    expect(week.attribution.namesCredit).toBeUndefined();
    expect(week.days[2]?.changes.toRussia).toStrictEqual([{ id: 703_448, agree: 4, of: 5 }]);
  });

  it("drops a bad holds row and keeps the rest", () => {
    const week = parsed({ ...fixtureBody, holds: { "1": "RRR", "2": "RR", "3": "RXR", abc: "RRR" } });
    expect([...week.holds.keys()]).toStrictEqual([1]);
  });

  it("rejects a wrong envelope", () => {
    expect(parseFrontWeek({ days: "nope" })).toBeUndefined();
    expect(parseFrontWeek(undefined)).toBeUndefined();
  });

  it("accepts an empty week", () => {
    expect(parsed({ ...fixtureBody, days: [], holds: {} }).days).toStrictEqual([]);
  });

  it("keeps the names credit when the server sends one", () => {
    const body = { ...fixtureBody, attribution: { ...fixtureBody.attribution, namesCredit: "Place names: GeoNames" } };
    expect(parsed(body).attribution.namesCredit).toBe("Place names: GeoNames");
  });
});

describe(holdOn, () => {
  it("reads who held a place on a day, and a place not listed is held by Ukraine", () => {
    const week = parsed();
    expect(holdOn(week, 703_448, 0)).toBe("U");
    expect(holdOn(week, 703_448, 1)).toBe("C");
    expect(holdOn(week, 703_448, 2)).toBe("R");
    expect(holdOn(week, 999_999_999, 0)).toBe("U");
  });
});

describe(changeCodes, () => {
  it("marks each day's change from the day's lists", () => {
    const week = parsed();
    expect(changeCodes(week, 703_448)).toBe("-CR");
    expect(changeCodes(week, 704_508)).toBe("--U");
    expect(changeCodes(week, 709_717)).toBe("---");
  });
});

describe(ageLine, () => {
  // Callers pass useServerNow() (src/lib/serverClock.ts), never new Date().
  it("says about a day behind until the newest day is over 3 days old", () => {
    expect(ageLine(weekEnding("2026-12-15"), new Date("2026-12-18T23:00:00Z"))).toBe(FRONT_FIXED_LINE);
    expect(ageLine(weekEnding("2026-12-15"), new Date("2026-12-19T00:00:00Z"))).toBe(
      "Places, not exact front lines. VIINA has not published since 15 Dec.",
    );
  });

  it("keeps the fixed line for an empty week", () => {
    expect(ageLine({ ...parsed(), days: [] }, new Date("2026-12-19T00:00:00Z"))).toBe(FRONT_FIXED_LINE);
  });
});

describe("front line copy", () => {
  it("uses no words that take sides or overclaim", () => {
    const all = [FRONT_FIXED_LINE, FRONT_AREA_NOTE, FRONT_SOURCE_LINE, FRONT_REVISION_NOTE].join(" ").toLowerCase();
    for (const word of ["conquer", "captur", "liberat", "lost", "advance", "quiet"]) {
      expect(all).not.toContain(word);
    }
  });
});
