import { AxeBuilder } from "@axe-core/playwright";
import type { Page } from "@playwright/test";

import { CHILE_EVENTS, stubCountries } from "./countryStubs.ts";
import { expect, test } from "./fixtures.ts";

async function violations(page: Page): Promise<string[]> {
  const results = await new AxeBuilder({ page }).analyze();
  return results.violations
    .filter((each) => each.impact === "serious" || each.impact === "critical")
    .map((each) => `${each.id}: ${each.help}`);
}

/** The regions this browser keeps, as stored. */
async function stored(page: Page): Promise<unknown> {
  const raw = await page.evaluate(() => localStorage.getItem("shield.regions"));
  const parsed: unknown = raw === null ? undefined : JSON.parse(raw);
  return typeof parsed === "object" && parsed !== null && "data" in parsed ? parsed.data : [];
}

/** Every events request the region pages make, by their query. */
function regionRequests(page: Page): URLSearchParams[] {
  const seen: URLSearchParams[] = [];
  page.on("request", (request) => {
    const url = new URL(request.url());
    const regional = url.searchParams.has("country") || url.searchParams.has("bbox");
    // The map's own requests carry a zoom; a region's never do.
    if (url.pathname === "/v1/events" && regional && !url.searchParams.has("zoom")) {
      seen.push(url.searchParams);
    }
  });
  return seen;
}

test.describe("saved regions, phone", () => {
  test.use({ viewport: { width: 390, height: 844 }, hasTouch: true });

  test("from the empty list: save a country, see it at a glance, then delete it", async ({ page }) => {
    await stubCountries(page, {}, CHILE_EVENTS);
    const requests = regionRequests(page);
    await page.goto("/saved");
    await expect(page.getByText("Watch the places that matter to you")).toBeVisible();
    expect(await violations(page)).toStrictEqual([]);

    await page.getByRole("link", { name: "Add region" }).tap();
    await expect(page).toHaveURL(/\/saved\/new$/u);
    const form = page.getByRole("form", { name: "New region" });
    await form.getByRole("searchbox", { name: "Country" }).fill("chi");
    await page.getByRole("list", { name: "Matching countries" }).getByRole("button", { name: /Chile/u }).tap();
    await expect(form.getByText(/Chosen: Chile/u)).toBeVisible();
    // The country's name is the region's until one is typed.
    await expect(form.getByRole("textbox", { name: "Name" })).toHaveValue("Chile");
    await form.getByRole("textbox", { name: "Name" }).fill("Family");
    await form.getByRole("button", { name: "Save region" }).tap();

    await expect(page).toHaveURL(/\/saved\/[0-9a-f-]{36}$/u);
    const detail = page.getByRole("article", { name: "Family" });
    await expect(detail.getByRole("heading", { name: "Family" })).toBeFocused();
    await expect(detail.getByText("Chile", { exact: true }).first()).toBeVisible();
    // Three events in Chile match the region's own filters (warnings and observed, moderate and up).
    await expect(detail.getByText("Active")).toBeVisible();
    await expect(detail.getByRole("button", { name: /Wildfire near Valparaíso/u })).toBeVisible();
    expect(requests.some((query) => query.get("country") === "CL" && query.get("limit") === "2000")).toBe(true);
    expect(await stored(page)).toMatchObject([{ name: "Family", area: { kind: "country" } }]);
    expect(await violations(page)).toStrictEqual([]);

    await detail.getByRole("button", { name: "Close" }).tap();
    await expect(page).toHaveURL(/\/saved$/u);
    const card = page.getByRole("link", { name: /Family/u });
    await expect(card).toContainText("Active: 3");
    await expect(card).toContainText("Severe+: 1");

    await card.tap();
    await page.getByRole("button", { name: "Delete region" }).tap();
    await expect(page.getByRole("group", { name: /Delete Family from this browser/u })).toBeVisible();
    await expect(page.getByRole("button", { name: "Cancel" })).toBeFocused();
    await page.getByRole("button", { name: "Delete", exact: true }).tap();
    await expect(page).toHaveURL(/\/saved$/u);
    await expect(page.getByText("Watch the places that matter to you")).toBeVisible();
    expect(await stored(page)).toStrictEqual([]);
  });

  test("a region saved in another browser is not found here", async ({ page }) => {
    await stubCountries(page, {});
    await page.goto("/saved/not-here");
    await expect(page.getByText("Region not found")).toBeVisible();
    await expect(page.getByText(/Saved regions stay in the browser they were made in/u)).toBeVisible();
  });
});

test.describe("saved regions, desktop", () => {
  test.use({ viewport: { width: 1280, height: 800 } });

  test("draws a box on the map, saves it and asks the server by its bounds", async ({ page }) => {
    await stubCountries(page, {}, CHILE_EVENTS);
    const requests = regionRequests(page);
    await page.goto("/saved/new");
    const map = page.getByTestId("hazard-map");
    await expect(map.locator("canvas")).toBeVisible();
    const form = page.getByRole("form", { name: "New region" });
    await form.getByRole("button", { name: "Draw a box" }).click();
    await form.getByRole("button", { name: "Draw on the map" }).click();
    const notice = page.getByText(/to draw a box/u);
    await expect(notice).toBeVisible();
    await expect(page.locator("[data-drawing]")).toHaveCount(1);

    // Escape ends a drawing without an area.
    await page.keyboard.press("Escape");
    await expect(notice).toHaveCount(0);
    await form.getByRole("button", { name: "Draw on the map" }).click();

    const box = await map.boundingBox();
    const at = (fx: number, fy: number): [number, number] => [
      (box?.x ?? 0) + (box?.width ?? 0) * fx,
      (box?.y ?? 0) + (box?.height ?? 0) * fy,
    ];
    await page.mouse.click(...at(0.45, 0.45));
    await page.mouse.move(...at(0.6, 0.6), { steps: 8 });
    await page.mouse.click(...at(0.6, 0.6));
    await expect(notice).toHaveCount(0);
    await expect(form.getByText(/Chosen: Drawn box/u)).toBeVisible();
    await expect(page.locator("[data-drawing]")).toHaveCount(0);

    await form.getByRole("textbox", { name: "Name" }).fill("Work trip");
    await form.getByRole("button", { name: "Save region" }).click();
    await expect(page.getByRole("article", { name: "Work trip" })).toBeVisible();
    await expect(page.getByRole("article", { name: "Work trip" }).getByText("Drawn box")).toBeVisible();
    // The region has its own totals, so the map's leave.
    await expect(page.getByRole("region", { name: "Summary" }).getByText("Observed events")).toHaveCount(0);
    expect(await stored(page)).toMatchObject([{ name: "Work trip", area: { kind: "box" } }]);
    await expect.poll(() => requests.some((query) => query.has("bbox"))).toBe(true);
    expect(await violations(page)).toStrictEqual([]);

    // Escape closes the region, as it closes a country, and focus lands on its card in the list.
    await page.keyboard.press("Escape");
    await expect(page).toHaveURL(/\/saved$/u);
    await expect(page.locator("[data-region-card]")).toBeFocused();
  });

  test("won't save without an area and a name, and says what is missing", async ({ page }) => {
    await stubCountries(page, {});
    await page.goto("/saved/new");
    const form = page.getByRole("form", { name: "New region" });
    await form.getByRole("button", { name: "Save region" }).click();
    await expect(form.getByText("Choose an area and a name to save.")).toBeVisible();
    await expect(page).toHaveURL(/\/saved\/new$/u);
    expect(await stored(page)).toStrictEqual([]);
  });
});
