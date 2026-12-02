import { describe, expect, it } from "vite-plus/test";

import type { Alert } from "@/domain/alerts.ts";

import { alertGroups } from "./alertGroups.ts";

function at(id: string, date: Date): Alert {
  return {
    id,
    eventId: id,
    regionId: "home",
    regionName: "Home",
    title: id,
    severity: "severe",
    sourceSeverity: undefined,
    kind: "warning",
    source: "meteoalarm",
    urgency: undefined,
    certainty: undefined,
    reason: "new",
    at: date.toISOString(),
    read: false,
    replayed: false,
  };
}

describe(alertGroups, () => {
  const now = new Date(2026, 11, 2, 9, 0);

  it("groups by the reader's own days, newest first, leaving empty groups out", () => {
    const groups = alertGroups(
      [
        at("early", new Date(2026, 11, 2, 0, 5)),
        at("old", new Date(2026, 10, 20, 12, 0)),
        at("late", new Date(2026, 11, 2, 8, 0)),
        at("eve", new Date(2026, 11, 1, 23, 59)),
      ],
      now,
    );
    expect(groups.map((group) => [group.label, group.alerts.map((each) => each.id)])).toStrictEqual([
      ["Today", ["late", "early"]],
      ["Yesterday", ["eve"]],
      ["Earlier", ["old"]],
    ]);
  });

  it("has no groups without alerts", () => {
    expect(alertGroups([], now)).toStrictEqual([]);
  });
});
