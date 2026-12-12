import { AxeBuilder } from "@axe-core/playwright";
import type { Locator, Page } from "@playwright/test";

import { expect, test } from "./fixtures.ts";

const HOUR_MS = 3_600_000;
const QUAKE = "6f1c2a7e-0000-4000-8000-0000000000e1";
const ASH = "6f1c2a7e-0000-4000-8000-0000000000e2";
const ASH_TITLE = "Volcanic ash from Santa Maria, Guatemala";
const VAAC = "Washington Volcanic Ash Advisory Center (NOAA)";

function hoursFromNow(hours: number): string {
  return new Date(Date.now() + hours * HOUR_MS).toISOString();
}

function list(events: readonly Record<string, unknown>[]): Record<string, unknown> {
  return { events, clusters: [], truncated: false, generatedAt: hoursFromNow(0) };
}

const quake = {
  id: QUAKE,
  source: "usgs",
  type: "earthquake",
  kind: "observed",
  status: "active",
  severity: "severe",
  sourceSeverity: "M 6.1 mww",
  title: "M 6.1 - 38 km W of Coquimbo, Chile",
  centroid: { latitude: -30.2, longitude: -71.6 },
  countries: [{ iso2: "CL", relation: "nearby", distanceKm: 38 }],
  observedAt: hoursFromNow(-0.1),
  updatedAt: hoursFromNow(-0.1),
  fetchedAt: hoursFromNow(0),
  attrs: {},
};

const ash = {
  id: ASH,
  source: "vaac-washington",
  type: "volcanic_ash",
  kind: "warning",
  status: "active",
  severity: "moderate",
  severityProvisional: true,
  sourceSeverity: "SFC/FL130",
  title: ASH_TITLE,
  centroid: { latitude: 14.76, longitude: -91.55 },
  countries: [{ iso2: "GT", relation: "within" }],
  observedAt: hoursFromNow(-2),
  updatedAt: hoursFromNow(-1),
  fetchedAt: hoursFromNow(0),
  attrs: { vnum: "342030", topFL: 130, baseFL: 0, motionDeg: 225, motionKt: 10, nextAdvisoryAt: hoursFromNow(2) },
};

const vaac = {
  id: "vaac-washington",
  name: VAAC,
  url: "https://vaac.example",
  license: "Public domain",
  attribution: VAAC,
  pollIntervalSeconds: 600,
  enabled: true,
  lastSuccessAt: hoursFromNow(0),
};

interface Served {
  hazards: URLSearchParams[];
  ash: URLSearchParams[];
}

/** Hazards and ash apart: both are `/v1/events`, the ash's with `type=volcanic_ash`. */
async function serve(page: Page, ashStatus = 200): Promise<Served> {
  const served: Served = { hazards: [], ash: [] };
  await page.route("**/v1/events?**", (route) => {
    const query = new URL(route.request().url()).searchParams;
    if (query.get("type") === "volcanic_ash") {
      served.ash.push(query);
      return ashStatus === 200
        ? route.fulfill({ json: list([ash]) })
        : route.fulfill({ status: ashStatus, json: { error: "unavailable" } });
    }
    served.hazards.push(query);
    return route.fulfill({ json: list([quake]) });
  });
  await page.route("**/v1/events/*", (route) =>
    route.fulfill({
      json: {
        ...ash,
        geometry: {
          type: "Polygon",
          coordinates: [
            [
              [-91.6, 14.7],
              [-91.2, 14.7],
              [-91.2, 15],
              [-91.6, 14.7],
            ],
          ],
        },
        sourceInfo: vaac,
        revisions: [],
        related: [],
      },
    }),
  );
  return served;
}

const toggle = (page: Page): Locator => page.getByRole("button", { name: "Volcanic ash", exact: true });
const legend = (page: Page): Locator => page.locator("[data-ash-legend]");
const section = (page: Page): Locator => page.locator("[data-ash-section]");

test.describe("volcanic ash", () => {
  test.use({ viewport: { width: 1280, height: 800 } });

  test("is off by default, and on asks for ash only, ungrouped, counted nowhere else", async ({ page }) => {
    const served = await serve(page);
    await page.goto("/map");
    await expect(toggle(page)).toHaveAttribute("aria-pressed", "false");
    const summary = page.getByRole("region", { name: "Summary" });
    await expect(summary.getByRole("button", { name: /^1\s*High severity/u })).toBeVisible();
    expect(served.ash).toHaveLength(0);

    await toggle(page).click();
    await expect(toggle(page)).toHaveAttribute("aria-pressed", "true");
    await expect.poll(() => served.ash.length).toBeGreaterThan(0);
    const [query] = served.ash;
    expect(query?.get("kind")).toBe("warning");
    expect(query?.get("since")).toBeNull();
    expect(Number(query?.get("zoom"))).toBeGreaterThanOrEqual(6);
    expect(served.hazards.every((each) => each.get("type") !== "volcanic_ash")).toBe(true);
    await expect(legend(page)).toContainText("Volcanic ash · 1 advisory in this view");
    await expect(legend(page)).toContainText(
      "Aviation advisories from the Washington VAAC (the Americas): ash in the air, not a hazard on the ground.",
    );
    // The official-warning advisory counts nowhere in the hazards' strip.
    await expect(summary.getByRole("button", { name: /^0\s*Official warnings/u })).toBeVisible();
  });

  test("is listed after the hazards and opens as ash", async ({ page }) => {
    await serve(page);
    await page.goto("/map");
    await toggle(page).click();
    await expect(section(page)).toContainText("Volcanic ash · aviation advisories");
    await section(page)
      .getByRole("button", { name: new RegExp(ASH_TITLE, "u") })
      .click();
    const inspector = page.getByRole("complementary", { name: "Inspector" });
    await expect(inspector.getByRole("heading", { name: ASH_TITLE })).toBeVisible();
    await expect(inspector.getByText("13,000 ft")).toBeVisible();
    await expect(inspector.getByText("SW at 10 kt")).toBeVisible();
    await expect(
      inspector.getByText(
        "Advice for aviation about ash in the air. Advisories carry no severity; every one is shown as moderate.",
      ),
    ).toBeVisible();
    await expect(inspector.getByText("Next advisory due")).toBeVisible();
    const results = await new AxeBuilder({ page }).analyze();
    const serious = results.violations.filter((each) => each.impact === "serious" || each.impact === "critical");
    expect(serious.map((each) => each.id)).toStrictEqual([]);
  });

  test("turns on and off with v, stays on across a reload, and goes in replay", async ({ page }) => {
    await serve(page);
    await page.route("**/v1/replay?**", (route) =>
      route.fulfill({ json: { ...list([quake]), asOf: hoursFromNow(-1) } }),
    );
    await page.goto("/map");
    await expect(toggle(page)).toBeVisible();
    await page.locator("body").press("v");
    await expect(legend(page)).toBeVisible();
    await page.reload();
    await expect(toggle(page)).toHaveAttribute("aria-pressed", "true");
    await expect(section(page)).toBeVisible();

    await page.getByRole("button", { name: "Replay", exact: true }).click();
    await expect(toggle(page)).toHaveCount(0);
    await expect(legend(page)).toHaveCount(0);
    await expect(section(page)).toHaveCount(0);
    await page.getByRole("button", { name: "Back to live" }).click();
    await expect(legend(page)).toBeVisible();

    await page.locator("body").press("v");
    await expect(legend(page)).toHaveCount(0);
    await expect(section(page)).toHaveCount(0);
  });

  test("a failed load says so in the key only, announced once", async ({ page }) => {
    await serve(page, 503);
    await page.goto("/map");
    await toggle(page).click();
    await expect(page.locator("[data-ash-legend] output")).toHaveText("Volcanic ash didn’t load");
    await expect(page.getByRole("alert")).toHaveCount(0);
  });
});
