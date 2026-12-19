import { AxeBuilder } from "@axe-core/playwright";
import type { Locator, Page } from "@playwright/test";

import { expect, test } from "./fixtures.ts";
import { serveFront } from "./frontLineStubs.ts";

const NAME = "Front line changes (Ukraine)";

async function noEvents(page: Page): Promise<void> {
  await page.route("**/v1/events?**", (route) =>
    route.fulfill({ json: { events: [], clusters: [], truncated: false, generatedAt: new Date().toISOString() } }),
  );
}

const toggle = (page: Page): Locator => page.getByRole("button", { name: NAME, exact: true });
const legend = (page: Page): Locator => page.locator("[data-front-legend]");

test.describe("front line changes", () => {
  test.use({ viewport: { width: 1280, height: 800 } });

  test("has no switch until the server lists VIINA", async ({ page }) => {
    await noEvents(page);
    const served = await serveFront(page, { listed: false });
    await page.goto("/map");
    await expect(page.getByRole("button", { name: "Live flights", exact: true })).toBeVisible();
    await expect(toggle(page)).toHaveCount(0);
    expect(served.weeks).toBe(0);
  });

  test("is off by default; on, it loads the week and its shapes once and shows the key", async ({ page }) => {
    await noEvents(page);
    const served = await serveFront(page);
    await page.goto("/map");
    await expect(toggle(page)).toHaveAttribute("aria-pressed", "false");
    expect(served.weeks).toBe(0);

    await toggle(page).click();
    await expect(toggle(page)).toHaveAttribute("aria-pressed", "true");
    await expect(legend(page)).toContainText(NAME);
    await expect(legend(page).getByRole("listitem")).toHaveText([
      "Held by Russia",
      "Contested, or the two maps differ",
      "Changed to Russia",
      "Changed to Ukraine",
    ]);
    await expect(legend(page)).toContainText("Places, not exact front lines. About one day behind.");
    await expect(legend(page).getByRole("link", { name: /Open Database License/u })).toHaveAttribute(
      "href",
      "https://opendatacommons.org/licenses/odbl/1-0/",
    );
    await expect.poll(() => served.shapes).toBe(1);
    expect(served.weeks).toBe(1);

    const results = await new AxeBuilder({ page }).include("[data-front-legend]").analyze();
    const serious = results.violations.filter((each) => each.impact === "serious" || each.impact === "critical");
    expect(serious.map((each) => each.id)).toStrictEqual([]);
  });

  test("stays on across a reload and steps aside for Replay", async ({ page }) => {
    await noEvents(page);
    await serveFront(page);
    await page.route("**/v1/replay?**", (route) =>
      route.fulfill({
        json: {
          events: [],
          clusters: [],
          truncated: false,
          generatedAt: new Date().toISOString(),
          asOf: new Date().toISOString(),
        },
      }),
    );
    await page.goto("/map");
    await toggle(page).click();
    await page.reload();
    await expect(toggle(page)).toHaveAttribute("aria-pressed", "true");
    await expect(legend(page)).toBeVisible();

    await page.getByRole("button", { name: "Replay", exact: true }).click();
    await expect(toggle(page)).toHaveCount(0);
    await expect(legend(page)).toHaveCount(0);
    await page.getByRole("button", { name: "Back to live" }).click();
    await expect(legend(page)).toBeVisible();
  });

  test("before the server's first load, the key says there is no data yet", async ({ page }) => {
    await noEvents(page);
    await serveFront(page, { answer: "notYet" });
    await page.goto("/map");
    await toggle(page).click();
    await expect(legend(page)).toContainText("Front line changes · no data yet");
    await expect(legend(page).getByRole("button", { name: "Retry" })).toHaveCount(0);
  });

  test("a failed load says so in the key only, announced once, with a retry", async ({ page }) => {
    await noEvents(page);
    const served = await serveFront(page, { answer: "fails" });
    await page.goto("/map");
    await toggle(page).click();
    await expect(page.locator("[data-front-legend] output")).toHaveText("Front line changes didn’t load");
    await expect(page.getByRole("alert")).toHaveCount(0);
    const before = served.weeks;
    await legend(page).getByRole("button", { name: "Retry" }).click();
    await expect.poll(() => served.weeks).toBeGreaterThan(before);
  });

  test("a stale source says no current data", async ({ page }) => {
    await noEvents(page);
    await serveFront(page, { stale: true });
    await page.goto("/map");
    await toggle(page).click();
    await expect(legend(page)).toContainText("Front line changes · no current data");
  });
});
