import { AxeBuilder } from "@axe-core/playwright";
import type { Page } from "@playwright/test";

import { expect } from "./fixtures.ts";
import type { Served } from "./liveStubs.ts";
import { ARRIVING, event, liveTest, READY, serveEvents, SEVERE_QUAKE } from "./liveStubs.ts";
import type { SseServer } from "./sseServer.ts";
import { change } from "./sseServer.ts";

const REGION_ID = "e2e-region-chile";
/** The stored blob's one-letter version field (`lib/storage`). */
const VERSION_FIELD = "v";
const EXTREME = "6f1c2a7e-0000-4000-8000-0000000000e3";
const SEEN = "6f1c2a7e-0000-4000-8000-0000000000e4";

/** A region saved for Chile with the default filters and alert preferences (severe and up). */
const REGION = {
  id: REGION_ID,
  name: "Family in Chile",
  area: { kind: "country", iso2: "CL", box: { west: -110, south: -56, east: -66, north: -17 } },
  filters: { types: ["earthquake"], minimumSeverity: "moderate", kinds: ["observed", "warning"] },
  prefs: { minimumSeverity: "severe", kinds: ["warning", "observed"], extremeBypass: false, notify: false },
  createdAt: "2026-12-02T10:00:00Z",
};

async function violations(page: Page): Promise<string[]> {
  const results = await new AxeBuilder({ page }).analyze();
  return results.violations
    .filter((each) => each.impact === "serious" || each.impact === "critical")
    .map((each) => `${each.id}: ${each.help}`);
}

/** The stream's ready, then the region seeded silently from its first load. */
async function seeded(page: Page, server: SseServer): Promise<void> {
  await expect.poll(() => server.open()).toBe(1);
  server.send(READY);
  await expect.poll(() => page.evaluate(() => localStorage.getItem("shield.alertBaseline") ?? "")).toContain(REGION_ID);
}

/** An event in Chile created on the stream. */
function created(served: Served, cursor: number, { id, title, severity }: Record<string, string>): string {
  return change(
    cursor,
    "event.created",
    event(id ?? ARRIVING, title ?? "", { centroid: served.where(), ...SEVERE_QUAKE, severity }),
  );
}

liveTest.describe("alerts, phone", () => {
  liveTest.use({ viewport: { width: 390, height: 844 }, hasTouch: true });

  liveTest.beforeEach(async ({ page }) => {
    await page.addInitScript(
      ({ region, field }) => {
        if (localStorage.getItem("shield.regions") === null) {
          localStorage.setItem("shield.regions", JSON.stringify({ [field]: 1, data: [region] }));
        }
      },
      { region: REGION, field: VERSION_FIELD },
    );
  });

  liveTest("a new event in a saved region alerts; Mark all read leaves the extreme one", async ({ page, server }) => {
    const served = await serveEvents(page);
    await page.goto("/map");
    const bell = page.getByRole("link", { name: /^Alerts/u });
    await expect(bell).toHaveAccessibleName("Alerts");
    await seeded(page, server);

    server.send(created(served, 47, { title: "M 6.1 - Arrived", severity: "severe" }));
    await expect(bell).toHaveAccessibleName("Alerts, 1 unread");
    server.send(created(served, 48, { id: EXTREME, title: "M 7.9 - Extreme", severity: "extreme" }));
    await expect(bell).toHaveAccessibleName("Alerts, 2 unread");

    await bell.click();
    const severe = page.getByRole("link", { name: /M 6\.1 - Arrived/u });
    const extreme = page.getByRole("link", { name: /M 7\.9 - Extreme/u });
    await expect(severe).toContainText("Family in Chile");
    await expect(severe).toContainText("Unread.");
    await expect(page.getByText("Alerts are checked while Aegis Terra is open in a browser tab.")).toBeVisible();
    expect(await violations(page)).toStrictEqual([]);

    // An extreme alert stays unread until it is opened.
    await page.getByRole("button", { name: "Mark all read" }).click();
    await expect(severe).not.toContainText("Unread.");
    await expect(extreme).toContainText("Unread.");
    await expect(page.getByText("Extreme alerts are marked read when you open them.")).toBeVisible();

    // Its event is gone by now: the detail says so, as for any event a source withdrew.
    await page.route(`**/v1/events/${EXTREME}`, (route) =>
      route.fulfill({ status: 404, json: { error: "not found" } }),
    );
    await extreme.click();
    await expect(page).toHaveURL(new RegExp(`/map\\?event=${EXTREME}`, "u"));
    await expect(page.getByText("This event is no longer published by its source")).toBeVisible();
    await expect(page.getByRole("link", { name: /^Alerts/u })).toHaveAccessibleName("Alerts");
  });

  liveTest(
    "an event already there when the region was seeded alerts only once it gets worse",
    async ({ page, server }) => {
      const served = await serveEvents(page);
      const known = (severity: string): Record<string, unknown> =>
        event(SEEN, "M 6.0 - Already there", { centroid: served.where(), ...SEVERE_QUAKE, severity });
      // The region's own load (no zoom, by country) finds the event already there.
      await page.route(
        (url) => url.pathname === "/v1/events" && url.searchParams.get("country") === "CL",
        (route) =>
          route.fulfill({
            json: { events: [known("severe")], clusters: [], truncated: false, generatedAt: new Date().toISOString() },
          }),
      );
      await page.goto("/map");
      await seeded(page, server);
      const bell = page.getByRole("link", { name: /^Alerts/u });

      server.send(change(47, "event.updated", known("severe")));
      server.send(change(48, "event.updated", known("extreme")));
      await expect(bell).toHaveAccessibleName("Alerts, 1 unread");
      await bell.click();
      await expect(page.getByRole("link", { name: /M 6\.0 - Already there/u })).toHaveCount(1);
    },
  );

  liveTest("Settings' Clear forgets the alerts", async ({ page, server }) => {
    const served = await serveEvents(page);
    await page.goto("/map");
    await seeded(page, server);
    server.send(created(served, 47, { title: "M 6.1 - Arrived", severity: "severe" }));
    await expect(page.getByRole("link", { name: /^Alerts/u })).toHaveAccessibleName("Alerts, 1 unread");

    await page.goto("/settings");
    await page.getByRole("button", { name: "Clear saved settings" }).click();
    await page.getByRole("button", { name: "Clear", exact: true }).click();
    await expect(page.getByText(/Saved regions and alerts are gone/u)).toBeVisible();
    expect(await page.evaluate(() => localStorage.getItem("shield.alerts"))).toBeNull();
  });
});
