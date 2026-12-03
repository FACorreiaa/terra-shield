import { describe, expect, it } from "vite-plus/test";

import { detailTimes, keyFigures, severityNote, showsProvisional } from "./eventFacts.ts";
import { makeEvent } from "./testEvents.ts";

/** The live Santa María advisory on 2026-12-03 (docs/attrs.md "Volcanic ash"). */
const santaMaria = (attrs: Record<string, unknown> = {}): ReturnType<typeof makeEvent> =>
  makeEvent({
    source: "vaac-washington",
    type: "volcanic_ash",
    kind: "warning",
    severity: "moderate",
    sourceSeverity: "SFC/FL130",
    severityProvisional: true,
    title: "Volcanic ash from Santa Maria, Guatemala",
    attrs: {
      vnum: "342030",
      volcano: "Santa Maria",
      topFL: 130,
      baseFL: 0,
      motionDeg: 225,
      motionKt: 10,
      identifiable: true,
      advisoryNumber: "2026/732",
      nextAdvisoryAt: "2026-12-03T04:00:00Z",
      severityProvisional: true,
      ...attrs,
    },
  });

const rows = (event: ReturnType<typeof makeEvent>): string[] =>
  keyFigures(event).map((figure) => `${figure.label}: ${figure.value}`);

describe("volcanic ash", () => {
  it("leads with how high the ash reaches, then where it is going", () => {
    expect(rows(santaMaria())).toStrictEqual([
      "Ash top: 13,000 ft",
      "Ash base: Surface",
      "Moving: SW at 10 kt",
      "Volcano: Santa Maria",
      "Advisory: 2026/732",
    ]);
    expect(keyFigures(santaMaria())[0]?.isLead).toBe(true);
  });

  it("turns north on both sides of 0°", () => {
    expect(rows(santaMaria({ motionDeg: 350 }))).toContain("Moving: N at 10 kt");
    expect(rows(santaMaria({ motionDeg: 10 }))).toContain("Moving: N at 10 kt");
  });

  it("says when no ash could be seen, and invents no height", () => {
    const clear = santaMaria({ identifiable: false, topFL: undefined, baseFL: undefined, motionDeg: undefined });
    expect(rows(clear)).toStrictEqual([
      "Ash: None identifiable in the latest advisory",
      "Volcano: Santa Maria",
      "Advisory: 2026/732",
    ]);
  });

  it("says why it is moderate, never that it is shown as minor", () => {
    expect(severityNote(santaMaria())).toBe(
      "Advice for aviation about ash in the air. Advisories carry no severity; every one is shown as moderate.",
    );
    expect(showsProvisional(santaMaria())).toBe(true);
  });

  it("says when the next advisory is due, until the event has ended", () => {
    const now = new Date("2026-12-03T02:00:00Z");
    expect(detailTimes(santaMaria(), now).at(-1)?.label).toBe("Next advisory due");
    expect(detailTimes({ ...santaMaria(), endedAt: "2026-12-03T01:00:00Z" }, now).at(-1)?.label).toBe("Ended");
  });
});
