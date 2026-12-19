import { describe, expect, it } from "vite-plus/test";

import { fixtureBody } from "./frontLine.fixture.ts";
import type { FrontDay, FrontWeek } from "./frontLine.ts";
import {
  FRONT_AREA_NOTE,
  FRONT_CONTESTED_LABEL,
  FRONT_FIXED_LINE,
  FRONT_REVISION_NOTE,
  FRONT_SOURCE_LINE,
  ageLine,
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

function places(count: number): number[] {
  return Array.from({ length: count }, (_unused, index) => index + 1);
}

function day(counts: { toRussia: number; toUkraine: number }, date: string): FrontDay {
  return {
    date,
    changes: { toRussia: places(counts.toRussia), toUkraine: places(counts.toUkraine) },
    areaKm2: { toRussia: 0, toUkraine: 0 },
  };
}

function weekEnding(date: string): FrontWeek {
  return { ...parsed(), days: [day({ toRussia: 0, toUkraine: 0 }, date)] };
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
  it("counts places in both directions", () => {
    expect(headline(day({ toRussia: 5, toUkraine: 2 }, "2026-12-15"))).toStrictEqual({
      title: "7 places changed hands",
      detail: "5 to Russia · 2 to Ukraine · as of 15 Dec, VIINA",
    });
  });

  it("says one place in the singular and leaves out a direction that is zero", () => {
    expect(headline(day({ toRussia: 1, toUkraine: 0 }, "2026-12-15"))).toStrictEqual({
      title: "1 place changed hands",
      detail: "1 to Russia · as of 15 Dec, VIINA",
    });
  });

  it("says no places changed hands, never that it was quiet", () => {
    expect(headline(day({ toRussia: 0, toUkraine: 0 }, "2026-12-15"))).toStrictEqual({
      title: "No places changed hands · as of 15 Dec, VIINA",
      detail: undefined,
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

describe("front line source line", () => {
  it("names the two maps and the rule, not VIINA's vote", () => {
    expect(FRONT_SOURCE_LINE).toBe(
      "Daily control by place, from the DeepStateMap and UAControlMap maps as coded by VIINA (Georgetown University). A place counts as changed only when both maps show it. About one day behind. Places, not exact front lines.",
    );
  });
});

describe("front line legend", () => {
  it("says a hatched place may be one the maps differ on", () => {
    expect(FRONT_CONTESTED_LABEL).toBe("Contested, or the two maps differ");
  });
});

describe(parseFrontWeek, () => {
  it("reads the fixture", () => {
    const week = parsed();
    expect(week.days.map((each) => each.date)).toStrictEqual(["2026-12-13", "2026-12-14", "2026-12-15"]);
    expect(week.shapesUrl).toBe("/v1/front-line/shapes/3f9ac1.geojson");
    expect(week.attribution.namesCredit).toBe("Place names: GeoNames (CC BY 4.0)");
    expect(week.days[2]?.changes.toRussia).toStrictEqual([703_448]);
  });

  it("reads the release and the maps it was built from", () => {
    const week = parsed();
    expect(week.attribution.uses).toBe("Built from DeepStateMap and UAControlMap");
    expect(week.version).toBe("20261216053606977543");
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

  it("reads a null names credit as none, not as a broken answer", () => {
    // A Go pointer field without omitempty sends JSON null; read from text, as the app reads it.
    const text = JSON.stringify(fixtureBody).replace('"Place names: GeoNames (CC BY 4.0)"', "null");
    const body: unknown = JSON.parse(text);
    expect(parsed(body).attribution.namesCredit).toBeUndefined();
  });

  it("rejects an answer whose every holds row is the wrong length", () => {
    expect(parseFrontWeek({ ...fixtureBody, holds: { "1": "UUURRRR", "2": "RRRRRRR" } })).toBeUndefined();
  });

  it("has no names credit when the server sends none", () => {
    const { namesCredit: _dropped, ...attribution } = fixtureBody.attribution;
    expect(parsed({ ...fixtureBody, attribution }).attribution.namesCredit).toBeUndefined();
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
    // Day 1's C is a hold, not a change: only one map had moved (spec §6.0).
    expect(changeCodes(week, 703_448)).toBe("--R");
    expect(changeCodes(week, 704_508)).toBe("--U");
    expect(changeCodes(week, 709_717)).toBe("---");
  });
});

describe(ageLine, () => {
  // `stale` is the server's flag for viina (/v1/sources): a wrong device clock alone can't trip the line.
  it("says about a day behind while the server doesn't call viina stale", () => {
    expect(ageLine(weekEnding("2026-12-15"), new Date("2026-12-25T00:00:00Z"), false)).toBe(FRONT_FIXED_LINE);
  });

  it("says VIINA has not published once the server calls it stale and the newest day is over 3 days old", () => {
    expect(ageLine(weekEnding("2026-12-15"), new Date("2026-12-18T23:00:00Z"), true)).toBe(FRONT_FIXED_LINE);
    expect(ageLine(weekEnding("2026-12-15"), new Date("2026-12-19T00:00:00Z"), true)).toBe(
      "Places, not exact front lines. VIINA has not published since 15 Dec.",
    );
  });

  it("keeps the fixed line for an empty week", () => {
    expect(ageLine({ ...parsed(), days: [] }, new Date("2026-12-19T00:00:00Z"), true)).toBe(FRONT_FIXED_LINE);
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
