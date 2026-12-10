import { AxeBuilder } from "@axe-core/playwright";
import type { Page } from "@playwright/test";

import { expect, test } from "./fixtures.ts";

const HOUR_MS = 3_600_000;
const VOLCANO = "6f1c2a7e-0000-4000-8000-0000000000c1";
const ALERT = "6f1c2a7e-0000-4000-8000-0000000000c2";
const VOLCANO_TITLE = "Kilauea Volcano, Hawaii";
const ALERT_TITLE = "Kilauea, Hawaii";
const USGS = "USGS Volcano Hazards Program";
const EONET = "NASA EONET";

function hoursFromNow(hours: number): string {
  return new Date(Date.now() + hours * HOUR_MS).toISOString();
}

function source(id: string, name: string): Record<string, unknown> {
  return {
    id,
    name,
    url: `https://${id}.example`,
    license: "Public domain",
    attribution: name,
    pollIntervalSeconds: 600,
    enabled: true,
    lastSuccessAt: hoursFromNow(0),
  };
}

function event(id: string, title: string, extra: Record<string, unknown>): Record<string, unknown> {
  return {
    id,
    status: "active",
    title,
    centroid: { latitude: 19.42, longitude: -155.29 },
    countries: [{ iso2: "US", relation: "within" }],
    observedAt: hoursFromNow(-2),
    updatedAt: hoursFromNow(-1),
    fetchedAt: hoursFromNow(0),
    ...extra,
  };
}

const volcano = event(VOLCANO, VOLCANO_TITLE, {
  source: "eonet",
  type: "volcano",
  kind: "observed",
  severity: "minor",
  severityProvisional: true,
  attrs: { vnum: "332010" },
});

const alert = event(ALERT, ALERT_TITLE, {
  source: "usgs-volcano",
  type: "volcano",
  kind: "warning",
  severity: "moderate",
  severityProvisional: false,
  sourceSeverity: "Advisory · aviation Yellow",
  attrs: { vnum: "332010", alertLevel: "ADVISORY", colorCode: "YELLOW" },
});

function detail(of: Record<string, unknown>, from: Record<string, unknown>, other: unknown): Record<string, unknown> {
  return {
    ...of,
    geometry: { type: "Point", coordinates: [-155.29, 19.42] },
    sourceInfo: from,
    revisions: [],
    related: [other],
  };
}

function link(to: Record<string, unknown>): Record<string, unknown> {
  const { id, source: from, type, kind, status, title } = to;
  return { id, source: from, type, kind, status, title };
}

/** `onMap` is what the map has; the rest is reached through a detail. */
async function stub(page: Page, onMap: readonly unknown[] = [volcano]): Promise<void> {
  const eonet = source("eonet", EONET);
  const usgs = source("usgs-volcano", USGS);
  const details = new Map([
    [VOLCANO, detail(volcano, eonet, link(alert))],
    [ALERT, detail(alert, usgs, link(volcano))],
  ]);
  await page.route("**/v1/events?**", (route) =>
    route.fulfill({ json: { events: onMap, clusters: [], truncated: false, generatedAt: hoursFromNow(0) } }),
  );
  await page.route("**/v1/sources", (route) => route.fulfill({ json: { sources: [eonet, usgs] } }));
  await page.route("**/v1/events/*", (route) => {
    const id = new URL(route.request().url()).pathname.split("/").pop() ?? "";
    return route.fulfill({ json: details.get(id) });
  });
}

test.describe("also reported by, desktop", () => {
  test.use({ viewport: { width: 1280, height: 800 } });

  test("opens the other source's record at its title, and Back returns", async ({ page }) => {
    await stub(page);
    await page.goto("/map");
    await page.getByRole("button", { name: /Kilauea/u }).click();
    const inspector = page.getByRole("complementary", { name: "Inspector" });
    const related = inspector.getByRole("region", { name: "Also reported by" });
    await expect(related.getByText("Official warning · Active")).toBeVisible();
    await related.getByRole("link", { name: /Volcano.*USGS Volcano Hazards Program/u }).click();

    await expect(page).toHaveURL(new RegExp(`event=${ALERT}`, "u"));
    const heading = inspector.getByRole("heading", { name: ALERT_TITLE });
    await expect(heading).toBeFocused();
    await expect(heading).toBeInViewport();
    // Linked, never merged: this record's own severity, not the first one's.
    await expect(inspector.getByText("Advisory · aviation Yellow")).toBeVisible();
    const results = await new AxeBuilder({ page }).include("aside[aria-label=Inspector]").analyze();
    expect(results.violations.map((each) => each.id)).toStrictEqual([]);

    await page.goBack();
    await expect(inspector.getByRole("heading", { name: VOLCANO_TITLE })).toBeVisible();
    await page.goBack();
    await expect(inspector).toHaveCount(0);
  });
});

test.describe("also reported by, gone", () => {
  test.use({ viewport: { width: 1280, height: 800 } });

  test("a report its source drops keeps the other sources' rows", async ({ page }) => {
    await stub(page);
    await page.goto(`/map?event=${VOLCANO}`);
    const inspector = page.getByRole("complementary", { name: "Inspector" });
    const related = inspector.getByRole("region", { name: "Also reported by" });
    await expect(related.getByRole("link")).toHaveCount(1);

    // The source drops it: the list's next copy is newer, and its detail is gone.
    const changed = { ...volcano, updatedAt: hoursFromNow(0) };
    await page.route("**/v1/events?**", (route) =>
      route.fulfill({ json: { events: [changed], clusters: [], truncated: false, generatedAt: hoursFromNow(0) } }),
    );
    await page.route(`**/v1/events/${VOLCANO}`, (route) =>
      route.fulfill({ status: 404, json: { error: "not found", code: "not_found" } }),
    );
    await page.keyboard.press("r");
    await expect(inspector.getByText(/no longer published by its source/u)).toBeVisible();
    await expect(related.getByRole("link", { name: /USGS Volcano Hazards Program/u })).toBeVisible();
    await related.getByRole("link").click();
    await expect(inspector.getByRole("heading", { name: ALERT_TITLE })).toBeFocused();
  });
});

test.describe("also reported by, both on the map", () => {
  test.use({ viewport: { width: 1280, height: 500 } });

  test("each report opens at its top, forward and Back", async ({ page }) => {
    await stub(page, [volcano, alert]);
    await page.goto(`/map?event=${VOLCANO}`);
    const inspector = page.getByRole("complementary", { name: "Inspector" });
    const row = inspector.getByRole("region", { name: "Also reported by" }).getByRole("link");
    await row.click();
    const second = inspector.getByRole("heading", { name: ALERT_TITLE });
    await expect(second).toBeFocused();
    await expect(second).toBeInViewport();

    await row.scrollIntoViewIfNeeded();
    await expect(second).not.toBeInViewport();
    await page.goBack();
    const first = inspector.getByRole("heading", { name: VOLCANO_TITLE });
    await expect(first).toBeInViewport();
    await expect(first).toBeFocused();
  });
});

test.describe("also reported by, phone", () => {
  test.use({ viewport: { width: 390, height: 844 }, hasTouch: true });

  test("the row is a full tap target and opens the other report at its top", async ({ page }) => {
    await stub(page);
    await page.goto(`/map?event=${VOLCANO}`);
    const row = page.getByRole("region", { name: "Also reported by" }).getByRole("link");
    await row.scrollIntoViewIfNeeded();
    const box = await row.boundingBox();
    expect(box?.height).toBeGreaterThanOrEqual(44);
    await row.tap();
    await expect(page.getByRole("heading", { name: ALERT_TITLE })).toBeInViewport();
    await expect(page.getByRole("region", { name: "Also reported by" }).getByText(EONET)).toBeAttached();
  });
});
