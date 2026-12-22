import { AxeBuilder } from "@axe-core/playwright";

import { expect, test, TILE_HOST } from "./fixtures.ts";

/** One server cluster over Western Europe, so the hazard layer has something to draw. */
const clusterList = {
  events: [],
  clusters: [
    {
      centroid: { latitude: 46.5, longitude: 4.2 },
      count: 14,
      maxSeverity: "extreme",
      types: { flood: 10, wind: 4 },
      severities: { extreme: 2, severe: 5, moderate: 7 },
      statuses: { active: 14 },
      activeSeverities: { extreme: 2, severe: 5, moderate: 7 },
      bbox: [-1.5, 42.1, 9.8, 50.9],
    },
  ],
  truncated: false,
  generatedAt: new Date().toISOString(),
};

const CLUSTER = "Cluster, 14 events, highest severity extreme";

test.beforeEach(async ({ page }) => {
  await page.route("**/v1/events?**", (route) => route.fulfill({ json: clusterList }));
});

test("falls back to the Natural Earth basemap when the tile host is down, hazards still drawn", async ({ page }) => {
  await page.route(TILE_HOST, (route) => route.abort("connectionrefused"));
  await page.goto("/map");
  await expect(page.locator(".maplibregl-ctrl-attrib")).toContainText("Natural Earth");
  await expect(page.getByRole("button", { name: CLUSTER })).toBeVisible();
});

test("credits OpenFreeMap when the tiles load", async ({ page }) => {
  await page.goto("/map");
  await expect(page.locator(".maplibregl-ctrl-attrib")).toContainText("OpenFreeMap");
  await expect(page.locator(".maplibregl-ctrl-attrib")).not.toContainText("Natural Earth");
  await expect(page.getByRole("button", { name: CLUSTER })).toBeVisible();
});

test("the map's credit sits on the app's dark panel, readable, not on MapLibre's white", async ({ page }) => {
  await page.goto("/map");
  const credit = page.locator(".maplibregl-ctrl-attrib");
  await expect(credit).toContainText("OpenFreeMap");
  const panel = await page.evaluate(() => {
    const probe = document.createElement("div");
    probe.style.backgroundColor = "var(--color-panel)";
    document.body.append(probe);
    const { backgroundColor } = getComputedStyle(probe);
    probe.remove();
    return backgroundColor;
  });
  await expect(credit).toHaveCSS("background-color", panel);
  const results = await new AxeBuilder({ page })
    .include(".maplibregl-ctrl-attrib")
    .withRules(["color-contrast"])
    .analyze();
  expect(results.violations.map((each) => each.id)).toStrictEqual([]);
});

test("keeps the chosen projection across visits", async ({ page }) => {
  await page.goto("/map");
  const layers = page.getByRole("button", { name: "Layers" });
  await layers.click();
  await expect(page.getByRole("radio", { name: "Globe" })).toBeChecked();
  await page.getByText("Flat", { exact: true }).click();
  await expect(page.getByRole("radio", { name: "Flat" })).toBeChecked();

  await page.keyboard.press("Escape");
  await expect(page.getByRole("radio", { name: "Flat" })).toBeHidden();
  await expect(layers).toBeFocused();

  // Closed, the menu leaves Escape alone: focus stays where it is.
  await page.getByRole("button", { name: "Zoom in" }).focus();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("button", { name: "Zoom in" })).toBeFocused();

  await page.reload();
  await page.getByRole("button", { name: "Layers" }).click();
  await expect(page.getByRole("radio", { name: "Flat" })).toBeChecked();
});

test("the controls reach the whole world and zoom, with no accessibility violations", async ({ page }) => {
  await page.goto("/map");
  await Promise.all(
    ["Show the whole world", "Zoom in", "Zoom out"].map((name) =>
      expect(page.getByRole("button", { name })).toBeEnabled(),
    ),
  );
  await page.getByRole("button", { name: "Layers" }).click();
  const results = await new AxeBuilder({ page }).include("[data-testid=hazard-map] + div").analyze();
  const serious = results.violations.filter((violation) => ["serious", "critical"].includes(violation.impact ?? ""));
  expect(serious).toStrictEqual([]);
});

test.describe("on a short phone (iPhone SE, Safari's bars showing)", () => {
  test.use({ viewport: { width: 375, height: 568 }, hasTouch: true });

  test("every control stays above the sheet and can be pressed, scrolling inside the column", async ({ page }) => {
    await page.goto("/map");
    const zoomOut = page.getByRole("button", { name: "Zoom out" });
    await expect(zoomOut).toBeEnabled();
    await zoomOut.scrollIntoViewIfNeeded();
    const handle = await page.getByRole("button", { name: /^Resize sheet/u }).boundingBox();
    const sheetTop = handle?.y ?? 0;
    const box = await zoomOut.boundingBox();
    const bottom = (box?.y ?? Number.POSITIVE_INFINITY) + (box?.height ?? 0);
    expect(bottom).toBeLessThanOrEqual(sheetTop);
    // Nor under the map's credit, two lines tall at this width.
    const credit = await page.locator(".maplibregl-ctrl-attrib").boundingBox();
    expect(bottom).toBeLessThanOrEqual(credit?.y ?? sheetTop);
    // Nothing on top of it: the press lands on the button itself.
    const onTop = await zoomOut.evaluate((button) => {
      const rect = button.getBoundingClientRect();
      return button.contains(document.elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2));
    });
    expect(onTop).toBe(true);
  });
});
