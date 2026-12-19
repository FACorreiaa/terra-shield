import { AxeBuilder } from "@axe-core/playwright";
import type { Locator, Page } from "@playwright/test";

import { expect, test } from "./fixtures.ts";
import { daysAgo, serveFront } from "./frontLineStubs.ts";

const NAME = "Front line changes (Ukraine)";

async function noEvents(page: Page): Promise<void> {
  await page.route("**/v1/events?**", (route) =>
    route.fulfill({ json: { events: [], clusters: [], truncated: false, generatedAt: new Date().toISOString() } }),
  );
}

const toggle = (page: Page): Locator => page.getByRole("button", { name: NAME, exact: true });
const legend = (page: Page): Locator => page.locator("[data-front-legend]");
const days = (page: Page): Locator => page.getByRole("slider", { name: "Front line day" });
const card = (page: Page): Locator => page.getByRole("region", { name: "Front line changes" });
const detailTitle = (page: Page): Locator => page.getByRole("heading", { level: 2, name: /^Changed hands/u });

/** "15 Dec" for a UTC day `count` days back, as the slider reads it. */
function label(count: number): string {
  return new Date(`${daysAgo(count)}T00:00:00Z`).toLocaleDateString("en-GB", {
    day: "numeric",
    month: "short",
    timeZone: "UTC",
  });
}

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

  test("while its cells load, the key says so and there is no slider yet", async ({ page }) => {
    await noEvents(page);
    await serveFront(page, { cells: "never" });
    await page.goto("/map");
    await toggle(page).click();
    await expect(legend(page)).toContainText("Front line changes · loading…");
    await expect(days(page)).toHaveCount(0);
  });

  test("a stale source says no current data", async ({ page }) => {
    await noEvents(page);
    await serveFront(page, { stale: true });
    await page.goto("/map");
    await toggle(page).click();
    await expect(legend(page)).toContainText("Front line changes · no current data");
  });

  test("the day slider steps published days by key and button, and asks for nothing new", async ({ page }) => {
    await noEvents(page);
    const served = await serveFront(page);
    await page.goto("/map");
    await expect(days(page)).toHaveCount(0);
    await toggle(page).click();
    await expect(days(page)).toHaveAttribute("aria-valuetext", label(1));
    await expect.poll(() => served.shapes).toBe(1);
    const asked = served.weeks + served.shapes;

    await days(page).focus();
    await page.keyboard.press("ArrowLeft");
    await expect(days(page)).toHaveAttribute("aria-valuetext", label(2));
    await page.keyboard.press("Home");
    await expect(days(page)).toHaveAttribute("aria-valuetext", label(3));
    await expect(page.getByRole("button", { name: "A day earlier" })).toBeDisabled();
    await page.getByRole("button", { name: "A day later" }).click();
    await expect(days(page)).toHaveAttribute("aria-valuetext", label(2));
    // The button kept focus; back on the slider, End goes to the newest day.
    await days(page).focus();
    await page.keyboard.press("End");
    await expect(days(page)).toHaveAttribute("aria-valuetext", label(1));
    expect(served.weeks + served.shapes).toBe(asked);

    // The slider and the time bar share a slot: Replay takes it.
    await page.getByRole("button", { name: "Replay", exact: true }).click();
    await expect(days(page)).toHaveCount(0);
  });
});

test.describe("front line changes, headline and detail", () => {
  test.use({ viewport: { width: 1280, height: 800 } });

  test("the card under the summary opens the day's changes in the inspector, and closing hands focus back", async ({
    page,
  }) => {
    await noEvents(page);
    await serveFront(page);
    await page.goto("/map");
    await toggle(page).click();
    await expect(card(page)).toContainText("2 places changed hands");
    await expect(card(page)).toContainText(`1 to Russia · 1 to Ukraine · as of ${label(1)}, VIINA`);

    await card(page).getByRole("button").click();
    await expect(detailTitle(page)).toHaveText(`Changed hands, ${label(1)}`);
    await expect(page.getByRole("list", { name: "To Russia" })).toContainText("Place 703448");
    await expect(page.getByText("To Russia ≈ 40 km²")).toBeVisible();
    const results = await new AxeBuilder({ page }).include("[data-detail-scroller]").analyze();
    const serious = results.violations.filter((each) => each.impact === "serious" || each.impact === "critical");
    expect(serious.map((each) => each.id)).toStrictEqual([]);

    await page.getByRole("button", { name: "Close", exact: true }).click();
    await expect(detailTitle(page)).toHaveCount(0);
    await expect(card(page).getByRole("button")).toBeFocused();
  });

  test("the key takes no presses beside it: the map there is still the map's", async ({ page }) => {
    await noEvents(page);
    await serveFront(page);
    await page.goto("/map");
    await toggle(page).click();
    const key = await legend(page).boundingBox();
    const beside = { left: (key?.x ?? 0) + (key?.width ?? 0) + 40, top: (key?.y ?? 0) + (key?.height ?? 0) / 2 };
    const hit = await page.evaluate(({ left, top }) => document.elementFromPoint(left, top)?.tagName, beside);
    expect(hit).toBe("CANVAS");
  });

  test("the headline follows the slider to a quiet day", async ({ page }) => {
    await noEvents(page);
    await serveFront(page);
    await page.goto("/map");
    await toggle(page).click();
    await page.getByRole("button", { name: "A day earlier" }).click();
    await expect(card(page)).toHaveText(`No places changed hands · as of ${label(2)}, VIINA`);
  });

  test("replay while the detail is open closes it", async ({ page }) => {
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
    await card(page).getByRole("button").click();
    await expect(detailTitle(page)).toBeVisible();
    await page.getByRole("button", { name: "Replay", exact: true }).click();
    await expect(detailTitle(page)).toHaveCount(0);
    await page.getByRole("button", { name: "Back to live" }).click();
    await expect(card(page)).toBeVisible();
    await expect(detailTitle(page)).toHaveCount(0);
  });
});

test.describe("front line changes on a phone", () => {
  test.use({ viewport: { width: 390, height: 844 }, hasTouch: true });

  test("from half height, the headline row opens the day's changes in the sheet", async ({ page }) => {
    await noEvents(page);
    await serveFront(page);
    await page.goto("/map");
    await toggle(page).tap();
    const handle = page.getByRole("button", { name: /^Resize sheet/u });
    const headline = page.getByRole("button", { name: /changed hands/u });
    // At peek the sheet keeps its one line: no headline there.
    await expect(headline).toHaveCount(0);
    await handle.tap();
    await expect(handle).toHaveAccessibleName(/half height/u);
    await headline.tap();
    await expect(page.getByRole("heading", { level: 2, name: `Changed hands, ${label(1)}` })).toBeVisible();
  });

  test("the day slider sits in the time bar's place, and the key clear of the controls", async ({ page }) => {
    await noEvents(page);
    await serveFront(page);
    await page.goto("/map");
    await toggle(page).tap();
    await expect(days(page)).toBeVisible();
    const slider = await page.getByRole("region", { name: "Front line days" }).boundingBox();
    const key = await legend(page).boundingBox();
    const controls = await toggle(page).boundingBox();
    expect(slider?.y ?? 0).toBeLessThan(key?.y ?? 0);
    expect((key?.x ?? 0) + (key?.width ?? 0)).toBeLessThanOrEqual(controls?.x ?? 0);
  });
});

test.describe("front line changes on a short phone (iPhone SE)", () => {
  test.use({ viewport: { width: 375, height: 568 }, hasTouch: true });

  test("with its switch and slider in, every control stays above the sheet and can be pressed", async ({ page }) => {
    await noEvents(page);
    await serveFront(page);
    await page.goto("/map");
    await toggle(page).tap();
    await expect(days(page)).toBeVisible();
    const zoomOut = page.locator("button[aria-label='Zoom out']");
    await zoomOut.scrollIntoViewIfNeeded();
    const handle = await page.getByRole("button", { name: /^Resize sheet/u }).boundingBox();
    const box = await zoomOut.boundingBox();
    expect((box?.y ?? Number.POSITIVE_INFINITY) + (box?.height ?? 0)).toBeLessThanOrEqual(handle?.y ?? 0);
    // Full size, the column scrolling rather than squeezing them (44 px, DESIGN.md §14).
    const heights = await page
      .getByTestId("map-controls-scroller")
      .getByRole("button")
      .evaluateAll((buttons) => buttons.map((button) => Math.round(button.getBoundingClientRect().height)));
    expect(heights.filter((height) => height < 44)).toStrictEqual([]);
    const onTop = await zoomOut.evaluate((button) => {
      const rect = button.getBoundingClientRect();
      return button.contains(document.elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2));
    });
    expect(onTop).toBe(true);
  });
});
