import { AxeBuilder } from "@axe-core/playwright";

import { expect, test } from "./fixtures.ts";

test.describe("privacy", () => {
  test("says what stays in the browser, from the footer, with no map loaded", async ({ page }) => {
    const tiles: string[] = [];
    page.on("request", (request) => {
      if (request.url().includes("openfreemap")) {
        tiles.push(request.url());
      }
    });
    await page.goto("/");
    await page.getByRole("navigation", { name: "Footer" }).getByRole("link", { name: "Privacy" }).click();
    await expect(page).toHaveURL(/\/privacy$/u);
    await expect(page.getByRole("heading", { name: "Privacy", level: 1 })).toBeVisible();
    await expect(page.getByText(/^Aegis Terra has no accounts, no tracking and no ads\./u)).toBeVisible();
    await expect(page.getByRole("heading", { level: 2 })).toHaveText([
      "Kept in this browser",
      "What our server sees",
      "Others who see your requests",
      "Notifications",
      "Hazard data",
    ]);
    const results = await new AxeBuilder({ page }).analyze();
    expect(results.violations.map((each) => each.id)).toStrictEqual([]);
    expect(tiles).toStrictEqual([]);
  });

  test("Settings links to it", async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto("/settings");
    await page.getByRole("region", { name: "On this device" }).getByRole("link", { name: "Privacy" }).click();
    await expect(page.getByRole("heading", { name: "Privacy", level: 1 })).toBeVisible();
  });
});
