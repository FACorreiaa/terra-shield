import { afterEach, beforeEach, describe, expect, it } from "vite-plus/test";

import type { Alert } from "@/domain/alerts.ts";

import {
  addAlerts,
  alertState,
  baseline,
  clearAlerts,
  markAllRead,
  markRead,
  MAX_ALERTS,
  resetAlertsForTests,
  setBaseline,
} from "./alertStore.ts";

/** The stored blob's one-letter version field (`lib/storage`). */
const VERSION_FIELD = "v";

function alert(id: string, overrides: Partial<Alert> = {}): Alert {
  return {
    id,
    eventId: `event-${id}`,
    regionId: "home",
    regionName: "Home",
    title: "Flood warning",
    severity: "severe",
    sourceSeverity: undefined,
    kind: "warning",
    source: "meteoalarm",
    urgency: undefined,
    certainty: undefined,
    reason: "new",
    at: "2026-12-02T12:00:00Z",
    read: false,
    replayed: false,
    ...overrides,
  };
}

/** Reads storage afresh, as another tab or a reload would. */
function reread(): readonly Alert[] {
  resetAlertsForTests();
  return alertState().alerts;
}

describe("alert store", () => {
  beforeEach(() => {
    localStorage.clear();
    resetAlertsForTests();
  });

  afterEach(() => {
    localStorage.clear();
  });

  it("keeps the newest first, never twice, and at most 500", () => {
    addAlerts([alert("a")]);
    addAlerts([alert("b"), alert("a", { title: "again" })]);
    expect(reread().map((each) => each.id)).toStrictEqual(["b", "a"]);
    expect(reread()[1]?.title).toBe("Flood warning");
    addAlerts([...Array.from({ length: MAX_ALERTS }).keys()].map((index) => alert(`n${index}`)));
    expect(reread()).toHaveLength(MAX_ALERTS);
    expect(reread().at(-1)?.id).toBe(`n${MAX_ALERTS - 1}`);
  });

  it("marks all read except extreme ones", () => {
    addAlerts([alert("a"), alert("x", { severity: "extreme" })]);
    markAllRead();
    expect(reread().map((each) => each.read)).toStrictEqual([true, false]);
    markRead("x");
    expect(reread().every((each) => each.read)).toBe(true);
  });

  it("reads corrupt or old storage as no alerts", () => {
    localStorage.setItem("shield.alerts", "{nope");
    expect(reread()).toStrictEqual([]);
    localStorage.setItem("shield.alerts", JSON.stringify({ [VERSION_FIELD]: 0, data: { alerts: [alert("a")] } }));
    expect(reread()).toStrictEqual([]);
  });

  it("keeps the baseline compact and reads it back", () => {
    setBaseline({ home: { seeded: true, events: { e1: { severity: "severe", warning: true } } } });
    expect(localStorage.getItem("shield.alertBaseline")).toContain('"severe!"');
    expect(baseline()).toStrictEqual({ home: { seeded: true, events: { e1: { severity: "severe", warning: true } } } });
  });

  it("returns only the alerts it didn't have", () => {
    addAlerts([alert("a")]);
    expect(addAlerts([alert("a"), alert("b")]).map((each) => each.id)).toStrictEqual(["b"]);
  });

  it("over 500, lets read and lesser alerts go before an unread extreme one", () => {
    addAlerts([alert("old extreme", { severity: "extreme" })]);
    addAlerts([...Array.from({ length: MAX_ALERTS }).keys()].map((index) => alert(`n${index}`)));
    const kept = reread();
    expect(kept).toHaveLength(MAX_ALERTS);
    expect(kept.at(-1)?.id).toBe("old extreme");
  });

  it("writes from what is stored now: another tab's new alert survives this tab's mark read", () => {
    addAlerts([alert("a")]);
    // Another tab adds "b"; this tab's copy hasn't heard yet.
    localStorage.setItem(
      "shield.alerts",
      JSON.stringify({ [VERSION_FIELD]: 1, data: { alerts: [alert("b"), alert("a")] } }),
    );
    markRead("a");
    expect(reread().map((each) => [each.id, each.read])).toStrictEqual([
      ["b", false],
      ["a", true],
    ]);
  });

  it("skips a row it can't read and keeps the others", () => {
    const rows = [{ id: "broken" }, alert("a"), alert("bad time", { at: "yesterday-ish" })];
    localStorage.setItem("shield.alerts", JSON.stringify({ [VERSION_FIELD]: 1, data: { alerts: rows } }));
    expect(reread().map((each) => each.id)).toStrictEqual(["a"]);
  });

  it("clear forgets alerts and baseline", () => {
    addAlerts([alert("a")]);
    setBaseline({ home: { seeded: true, events: {} } });
    clearAlerts();
    expect(alertState().alerts).toStrictEqual([]);
    expect(reread()).toStrictEqual([]);
    expect(baseline()).toStrictEqual({});
  });
});
