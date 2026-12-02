import { AxeBuilder } from "@axe-core/playwright";
import type { Page } from "@playwright/test";

import { event, QUAKE, stubCountries } from "./countryStubs.ts";
import { expect, test } from "./fixtures.ts";

const NO_EVENTS = { events: [], clusters: [], truncated: false, generatedAt: new Date().toISOString() };

async function serveEmpty(page: Page): Promise<void> {
  await page.route("**/v1/events?**", (route) => route.fulfill({ json: NO_EVENTS }));
}

async function violations(page: Page): Promise<string[]> {
  const results = await new AxeBuilder({ page }).analyze();
  return results.violations
    .filter((each) => each.impact === "serious" || each.impact === "critical")
    .map((each) => `${each.id}: ${each.help}`);
}

/** The saved choices, as this browser keeps them ("" when nothing is kept). */
function kept(page: Page): Promise<{ filters: string; map: string }> {
  return page.evaluate(() => ({
    filters: localStorage.getItem("shield.filters") ?? "",
    map: localStorage.getItem("shield.map") ?? "",
  }));
}

const NOTHING_KEPT = { filters: "", map: "" };

test.describe("settings, phone", () => {
  test.use({ viewport: { width: 390, height: 844 }, hasTouch: true });

  test("opens from the capsule at full height, and Done gives focus back to it", async ({ page }) => {
    await serveEmpty(page);
    await page.goto("/map");
    const handle = page.getByRole("button", { name: /^Resize sheet/u });
    await page.getByRole("banner").getByRole("link", { name: "Settings" }).press("Enter");
    await expect(page).toHaveURL(/\/settings$/u);
    await expect(handle).toHaveAccessibleName("Resize sheet, now full height");
    await expect(page.getByRole("heading", { name: "Settings", level: 1 })).toBeFocused();
    await expect(page.getByRole("region", { name: "About" })).toContainText(/Build \S+/u);
    await expect(page.getByText(/does not replace your national emergency service/u)).toHaveCount(1);
    expect(await violations(page)).toStrictEqual([]);

    await page.getByRole("button", { name: "Done" }).press("Enter");
    await expect(page).toHaveURL(/\/map$/u);
    await expect(handle).toHaveAccessibleName("Resize sheet, now collapsed");
    await expect(page.getByRole("banner").getByRole("link", { name: "Settings" })).toBeFocused();
  });

  test("the capsule keeps Settings in reach while offline, with Retry", async ({ page, context }) => {
    await serveEmpty(page);
    await page.goto("/map");
    await expect(page.getByText(/Updated/u).first()).toBeVisible();
    await context.setOffline(true);
    const capsule = page.getByRole("banner");
    await expect(capsule.getByRole("button", { name: "Retry" })).toBeVisible();
    const settings = await capsule.getByRole("link", { name: "Settings" }).boundingBox();
    expect((settings?.x ?? 0) + (settings?.width ?? 0)).toBeLessThanOrEqual(390);
    expect(settings?.height ?? 0).toBeGreaterThanOrEqual(44);
    await context.setOffline(false);
  });
});

test.describe("settings, phone, with an event open", () => {
  test.use({ viewport: { width: 390, height: 844 }, hasTouch: true });

  test("closes the event over the sheet, and Done comes back to it", async ({ page }) => {
    await stubCountries(page, {}, [event(QUAKE, "M 4.9 - Antofagasta")]);
    await page.goto(`/map?event=${QUAKE}`);
    await expect(page.getByRole("heading", { name: "M 4.9 - Antofagasta" })).toBeVisible();
    await page.getByRole("banner").getByRole("link", { name: "Settings" }).tap();
    await expect(page).toHaveURL(/\/settings$/u);
    await expect(page.getByRole("heading", { name: "M 4.9 - Antofagasta" })).toHaveCount(0);
    await page.getByRole("button", { name: "Done" }).tap();
    await expect(page).toHaveURL(new RegExp(`/map\\?event=${QUAKE}$`, "u"));
    await expect(page.getByRole("heading", { name: "M 4.9 - Antofagasta" })).toBeVisible();
  });
});

test.describe("settings, desktop", () => {
  test.use({ viewport: { width: 1280, height: 800 } });

  test("`,` opens Settings, and the projection chosen there is the map's", async ({ page }) => {
    await serveEmpty(page);
    await page.goto("/map");
    await expect(page.getByTestId("hazard-map").locator("canvas")).toBeVisible();
    await page.keyboard.press(",");
    await expect(page).toHaveURL(/\/settings$/u);
    await expect(page.getByRole("heading", { name: "Settings", level: 1 })).toBeVisible();
    const projection = page.getByRole("group", { name: "Projection" });
    await projection.getByText("Flat").click();
    await expect(projection.getByRole("radio", { name: "Flat" })).toBeChecked();
    const saved = await kept(page);
    expect(saved.map).toContain("mercator");
    // The map's own layers panel reads the same choice.
    await page.getByRole("button", { name: "Layers" }).click();
    await expect(page.getByRole("group", { name: "Map" }).getByRole("radio", { name: "Flat" })).toBeChecked();
  });

  test("Clear asks first, then forgets the filters, layers and projection", async ({ page }) => {
    await serveEmpty(page);
    await page.goto("/settings");
    await page.getByRole("group", { name: "Projection" }).getByText("Flat").click();
    // `h` from outside the radios, which keep their own keys.
    await page.getByRole("heading", { name: "Settings", level: 1 }).click();
    await page.keyboard.press("h");
    await expect.poll(() => kept(page)).not.toStrictEqual(NOTHING_KEPT);
    const before = await kept(page);
    expect(before.filters).not.toBe("");

    // Cancel changes nothing and puts focus back.
    await page.getByRole("button", { name: "Clear saved settings" }).click();
    await page.getByRole("button", { name: "Cancel" }).click();
    await expect(page.getByRole("button", { name: "Clear saved settings" })).toBeFocused();
    const cancelled = await kept(page);
    expect(cancelled.map).toContain("mercator");

    await page.getByRole("button", { name: "Clear saved settings" }).click();
    await expect(page.getByRole("group", { name: /This can’t be undone/u })).toBeVisible();
    await expect(page.getByRole("button", { name: "Cancel" })).toBeFocused();
    await page.getByRole("button", { name: "Clear", exact: true }).click();
    await expect(page.getByText(/^Cleared\./u)).toBeVisible();
    await expect(page.getByRole("button", { name: "Clear saved settings" })).toBeFocused();
    await expect(page.getByRole("group", { name: "Projection" }).getByRole("radio", { name: "Globe" })).toBeChecked();
    expect(await kept(page)).toStrictEqual(NOTHING_KEPT);
    // The map follows at once: the heat layer's switch is off again.
    await expect(page.getByRole("button", { name: "Satellite heat detections" })).toHaveAttribute(
      "aria-pressed",
      "false",
    );
    // "Cleared" stays true only until a choice changes again.
    await page.getByRole("group", { name: "Projection" }).getByText("Flat").click();
    await expect(page.getByText(/^Cleared\./u)).toHaveCount(0);
    await page.getByRole("group", { name: "Projection" }).getByText("Globe").click();
    await page.evaluate(() => {
      localStorage.clear();
    });

    // Still cleared after a reload: nothing in memory wrote the old choices back.
    await page.reload();
    await expect(page.getByRole("group", { name: "Projection" }).getByRole("radio", { name: "Globe" })).toBeChecked();
    expect(await kept(page)).toStrictEqual(NOTHING_KEPT);
  });

  test("the header and footer lead to it", async ({ page }) => {
    await serveEmpty(page);
    await page.route("**/v1/sources", (route) => route.fulfill({ json: { sources: [] } }));
    await page.goto("/");
    await expect(page.getByRole("contentinfo").getByRole("link", { name: "Settings" })).toBeVisible();
    await page.getByRole("navigation", { name: "Site" }).getByRole("link", { name: "Settings" }).click();
    await expect(page).toHaveURL(/\/settings$/u);
    await expect(
      page.getByRole("navigation", { name: "Site" }).getByRole("link", { name: "Settings" }),
    ).toHaveAttribute("aria-current", "page");
  });
});
