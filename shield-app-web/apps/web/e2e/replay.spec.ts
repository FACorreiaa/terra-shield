import { AxeBuilder } from "@axe-core/playwright";
import type { Locator, Page } from "@playwright/test";

import { expect, test } from "./fixtures.ts";
import { HOUR_MS, LATER, LIVE_TITLE, QUAKE_TITLE, STATUS, stub } from "./replayStubs.ts";

/** No serious finding on the page, and none at all in the bar. */
async function expectAccessible(page: Page): Promise<void> {
  const whole = await new AxeBuilder({ page }).analyze();
  const serious = whole.violations.filter((each) => each.impact === "serious" || each.impact === "critical");
  expect(serious.map((each) => each.id)).toStrictEqual([]);
  expect(whole.violations.map((each) => each.id)).not.toContain("landmark-unique");
  const bar = await new AxeBuilder({ page }).include("section[aria-label='Replay controls']").analyze();
  expect(bar.violations.map((each) => each.id)).toStrictEqual([]);
}

async function heightOf(locator: Locator): Promise<number | undefined> {
  const box = await locator.boundingBox();
  return box?.height;
}

test.describe("replay, desktop", () => {
  test.use({ viewport: { width: 1280, height: 800 } });

  test("shows a past minute, never as live, and goes back", async ({ page }) => {
    const served = await stub(page);
    await page.goto("/map");
    const summary = page.getByRole("region", { name: "Summary" });
    await expect(page.getByRole("button", { name: LIVE_TITLE })).toBeVisible();

    await page.getByRole("button", { name: "Replay", exact: true }).click();
    const bar = page.getByRole("region", { name: "Replay controls" });
    await expect(summary.getByText(STATUS)).toBeVisible();
    await expect(page.getByRole("heading", { name: "Replay", level: 1 })).toBeVisible();
    await expect(page.getByRole("button", { name: LIVE_TITLE })).toHaveCount(0);
    await expect(page.getByRole("button", { name: QUAKE_TITLE })).toBeVisible();
    await expect(bar.getByText("Areas are shown as they are now.")).toBeVisible();
    await expect(bar.getByRole("radio", { name: "7 d" })).toBeChecked();

    const [first] = served.asked;
    expect(first?.has("status")).toBe(false);
    expect(first?.has("since")).toBe(false);
    expect(first?.get("at")).toMatch(/T\d{2}:00:00\.000Z$/u);
    await expectAccessible(page);

    await bar.getByRole("button", { name: "Back to live" }).click();
    await expect(page.getByRole("button", { name: LIVE_TITLE })).toBeVisible();
    await expect(summary.getByText(/^Updated/u)).toBeVisible();
    await expect(page.getByRole("button", { name: "Replay", exact: true })).toBeFocused();
  });

  test("a scrub asks once it pauses, a step moves one frame, and a range keeps the time", async ({ page }) => {
    const served = await stub(page);
    await page.goto("/map");
    await page.getByRole("button", { name: "Replay", exact: true }).click();
    const slider = page.getByRole("slider", { name: "Replay time" });
    await expect.poll(() => served.asked.length).toBe(1);
    const newest = Date.parse(served.asked[0]?.get("at") ?? "");

    // Three moves in one go, as a drag: real presses could be slower than the pause on a busy machine.
    await slider.evaluate((thumb: HTMLInputElement) => {
      for (let move = 0; move < 3; move += 1) {
        thumb.stepDown();
        thumb.dispatchEvent(new Event("input", { bubbles: true }));
      }
    });
    await expect.poll(() => served.asked.at(-1)?.get("at")).toBe(new Date(newest - 3 * HOUR_MS).toISOString());
    expect(served.asked).toHaveLength(2);
    await page.getByRole("button", { name: "1 hour earlier" }).click();
    const fourBack = new Date(newest - 4 * HOUR_MS).toISOString();
    await expect.poll(() => served.asked.at(-1)?.get("at")).toBe(fourBack);
    const time = page
      .getByRole("region", { name: "Replay controls" })
      .getByText(/^\d{1,2} [A-Z][a-z]{2}, \d\d:\d\d · /u);
    const words = await time.textContent();
    const shown = words?.split(" · ")[0];

    // The radio itself is visually hidden: its label takes the press.
    await page.getByRole("radiogroup", { name: "Replay range" }).getByText("24 h").click();
    await expect(page.getByRole("button", { name: "10 minutes later" })).toBeEnabled();
    await expect(time).toHaveText(new RegExp(`^${shown ?? "none"} · `, "u"));
    expect(served.asked.at(-1)?.get("at")).toBe(fourBack);
  });

  test("the keyboard keeps its place through the ranges and out of replay", async ({ page }) => {
    await stub(page);
    await page.goto("/map");
    await page.getByRole("button", { name: "Replay", exact: true }).click();
    const bar = page.getByRole("region", { name: "Replay controls" });
    await bar.getByRole("radio", { name: "7 d" }).focus();
    await page.keyboard.press("ArrowRight");
    await expect(bar.getByRole("radio", { name: "90 d" })).toBeFocused();
    await page.keyboard.press("ArrowLeft");
    await page.keyboard.press("ArrowLeft");
    await expect(bar.getByRole("radio", { name: "24 h" })).toBeFocused();

    await bar.getByRole("button", { name: "10 minutes earlier" }).focus();
    await page.keyboard.press("t");
    await expect(bar).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Replay", exact: true })).toBeFocused();
  });

  test("an event opens as it is now, with its severity then", async ({ page }) => {
    await stub(page);
    await page.goto("/map");
    await page.getByRole("button", { name: "Replay", exact: true }).click();
    await page.getByRole("button", { name: QUAKE_TITLE }).click();
    const inspector = page.getByRole("complementary", { name: "Inspector" });
    const note = inspector.getByRole("region", { name: "In replay" });
    await expect(note.getByText("Extreme")).toBeVisible();
    await expect(note.getByText(/PAGER red/u)).toBeVisible();
    await expect(note.getByText("Its severity then. The rest of this page is as it is now.")).toBeVisible();
    const today = inspector.getByRole("region", { name: "Severity" });
    await expect(today.getByText("Moderate")).toBeVisible();
    await expect(today.getByText(/PAGER green/u)).toBeVisible();

    // Not in the frame (it began later): no severity then to show.
    await page.goto(`/map?event=${LATER}`);
    await expect(inspector.getByRole("heading", { level: 2 })).toBeVisible();
    await expect(note).toHaveCount(0);
    await page.getByRole("button", { name: "Replay", exact: true }).click();
    await expect(note.getByText("This page shows the event as it is now.")).toBeVisible();
  });

  test("hides the layers and their keys, and leaves the choices as they were", async ({ page }) => {
    const served = await stub(page);
    await page.goto("/map");
    const heat = page.getByRole("button", { name: "Satellite heat detections" });
    await heat.click();
    await expect.poll(() => served.layers.length).toBeGreaterThan(0);
    await page.keyboard.press("t");
    await expect(page.getByText(STATUS)).toBeVisible();
    await expect(heat).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Live flights" })).toHaveCount(0);
    const before = served.layers.length;
    await page.keyboard.press("h");
    await page.keyboard.press("a");
    // A new view is what would load a layer: none may go out for it.
    await page.getByRole("button", { name: "Zoom in" }).click();
    await expect.poll(() => served.asked.length).toBeGreaterThanOrEqual(2);
    await page.waitForTimeout(1000);
    expect(served.layers).toHaveLength(before);
    await page.keyboard.press("t");
    await expect(heat).toHaveAttribute("aria-pressed", "true");
    await expect(page.getByRole("button", { name: "Live flights" })).toHaveAttribute("aria-pressed", "false");
  });

  test("offers only the filters that apply then", async ({ page }) => {
    await stub(page);
    await page.goto("/map");
    await page.getByRole("button", { name: /^Filters/u }).click();
    const sheet = page.getByRole("dialog", { name: "Filters" });
    await sheet.getByRole("switch", { name: /resolved/iu }).click();
    await sheet.getByRole("button", { name: "Done" }).click();
    const chip = page.getByRole("button", { name: /^Remove filter/u });
    await expect(chip).toHaveCount(1);

    await page.getByRole("button", { name: "Replay", exact: true }).click();
    await expect(page.getByText(STATUS)).toBeVisible();
    await expect(chip).toHaveCount(0);
    await page.getByRole("button", { name: /^Filters/u }).click();
    await expect(sheet.getByText(/^Replay lists the events that were active then\./u)).toBeVisible();
    await expect(sheet.getByRole("switch", { name: /resolved|heat/iu })).toHaveCount(0);
    // Nothing replay applies is set: no Reset to clear the live map's choices with.
    await expect(sheet.getByRole("button", { name: "Reset" })).toHaveCount(0);
    await sheet.getByRole("button", { name: "Done" }).click();

    await page.getByRole("button", { name: "Back to live" }).click();
    await expect(chip).toHaveCount(1);
  });

  test("other sections are live, the map picks replay up again, and a reload is live", async ({ page }) => {
    await stub(page);
    await page.goto("/map");
    await page.getByRole("button", { name: "Replay", exact: true }).click();
    await expect(page.getByText(STATUS)).toBeVisible();
    await page.getByRole("link", { name: "Countries" }).first().click();
    await expect(page.getByRole("slider")).toHaveCount(0);
    await expect(page.getByRole("region", { name: "Summary" }).getByText(/^Updated/u)).toBeVisible();
    await page.getByRole("link", { name: "Monitor" }).first().click();
    await expect(page.getByText(STATUS)).toBeVisible();
    await page.reload();
    await expect(page.getByRole("button", { name: LIVE_TITLE })).toBeVisible();
    await expect(page.getByRole("slider")).toHaveCount(0);
  });

  test("a failed frame keeps the last one, says why, and tries again", async ({ page }) => {
    const served = await stub(page);
    await page.goto("/map");
    await page.getByRole("button", { name: "Replay", exact: true }).click();
    await expect(page.getByText(STATUS)).toBeVisible();
    const shown = await page.getByText(STATUS).textContent();
    served.refuse({ status: 400, code: "replay_too_old" });
    await page.getByRole("button", { name: "1 hour earlier" }).click();
    await expect(page.getByText("Replay goes back 90 days.")).toBeVisible({ timeout: 10_000 });
    await expect(page.getByText(STATUS)).toHaveText(shown ?? "");
    await expect(page.getByRole("button", { name: QUAKE_TITLE })).toBeVisible();
    served.refuse(undefined);
    await page.getByRole("button", { name: "Retry" }).click();
    await expect(page.getByText("Replay goes back 90 days.")).toHaveCount(0);
    await expect(page.getByText(STATUS)).not.toHaveText(shown ?? "");
  });
});

test.describe("replay, phone", () => {
  test.use({ viewport: { width: 390, height: 844 }, hasTouch: true });

  test("the bar sits under the capsule, clear of the chips and the controls, with full targets", async ({ page }) => {
    await stub(page);
    await page.goto("/map");
    const button = page.getByRole("button", { name: "Replay", exact: true });
    await button.tap();
    await expect(page.getByText(STATUS)).toBeVisible();
    const bar = page.getByRole("region", { name: "Replay controls" });
    // The whole time is read, never cut short: it is what says this isn't now.
    const cut = await page.getByText(STATUS).evaluate((line) => line.scrollWidth - line.clientWidth);
    expect(cut).toBeLessThanOrEqual(0);
    const box = await bar.boundingBox();
    const capsule = await page.getByRole("banner").boundingBox();
    const filters = await page.locator("[data-filters-button]").boundingBox();
    const control = await button.boundingBox();
    expect(box?.height).toBe(140);
    expect(box?.y).toBeGreaterThanOrEqual((capsule?.y ?? 0) + (capsule?.height ?? 0));
    const bottom = (box?.y ?? 0) + (box?.height ?? 0);
    expect(filters?.y).toBeGreaterThanOrEqual(bottom);
    expect(control?.y).toBeGreaterThanOrEqual((filters?.y ?? 0) + (filters?.height ?? 0));
    const parts = await bar.getByRole("button").all();
    const sizes = await Promise.all(parts.map((part) => part.boundingBox()));
    expect(Math.min(...sizes.flatMap((size) => [size?.width ?? 0, size?.height ?? 0]))).toBeGreaterThanOrEqual(44);
    await expectAccessible(page);
    await bar.getByRole("button", { name: "Back to live" }).tap();
    await expect(bar).toHaveCount(0);
  });

  test("with the sheet up, the bar keeps one row, so the map keeps room", async ({ page }) => {
    const served = await stub(page);
    await page.goto("/map");
    await page.getByRole("button", { name: "Replay", exact: true }).tap();
    const bar = page.getByRole("region", { name: "Replay controls" });
    await expect(page.getByText(STATUS)).toBeVisible();
    const handle = page.getByRole("button", { name: /^Resize sheet/u });
    await handle.tap();
    await expect(handle).toHaveAccessibleName(/half/u);
    await expect.poll(() => heightOf(bar)).toBe(52);
    await expect(bar.getByRole("radiogroup")).toHaveCount(0);
    await expect(bar.getByText(/^\d{1,2} [A-Z][a-z]{2}, \d\d:30$/u)).toBeVisible();
    const parts = await bar.getByRole("button").all();
    const sizes = await Promise.all(parts.map((part) => part.boundingBox()));
    expect(Math.min(...sizes.flatMap((size) => [size?.width ?? 0, size?.height ?? 0]))).toBeGreaterThanOrEqual(44);
    await expectAccessible(page);

    await expect.poll(() => served.asked.length).toBeGreaterThan(0);
    const newest = Date.parse(served.asked.at(-1)?.get("at") ?? "");
    await bar.getByRole("button", { name: "1 hour earlier" }).tap();
    await expect.poll(() => served.asked.at(-1)?.get("at")).toBe(new Date(newest - HOUR_MS).toISOString());

    // Down to peek, the whole bar is back.
    await handle.tap();
    await handle.tap();
    await expect(handle).toHaveAccessibleName(/collapsed/u);
    await expect.poll(() => heightOf(bar)).toBe(140);
    await bar.getByRole("button", { name: "Back to live" }).tap();
    await expect(bar).toHaveCount(0);
  });
});

test.describe("replay, a browser clock 2 h ahead", () => {
  test.use({ viewport: { width: 1280, height: 800 } });

  test("the bar moves onto the server's clock and never names a minute to come", async ({ page }) => {
    const served = await stub(page);
    const server = Date.now();
    await page.clock.install({ time: server + 2 * HOUR_MS });
    // The server refuses minutes past its own now, as it does (ADR 39), and says its time.
    await page.route("**/v1/replay?**", async (route) => {
      const at = Date.parse(new URL(route.request().url()).searchParams.get("at") ?? "");
      if (at <= server) {
        await route.fallback();
        return;
      }
      served.asked.push(new URL(route.request().url()).searchParams);
      await route.fulfill({
        status: 400,
        headers: { date: new Date(server).toUTCString() },
        json: { error: true, code: "replay_future", reason: "at is in the future" },
      });
    });
    await page.goto("/map");
    await page.getByRole("button", { name: "Replay", exact: true }).click();
    const bar = page.getByRole("region", { name: "Replay controls" });
    // The newest frame is the last whole hour by the server's clock, not by this browser's.
    const newest = new Date(Math.floor(server / HOUR_MS) * HOUR_MS);
    // Named on this browser's clock, Asia/Kolkata (playwright.config.ts): 5 h 30 min east of UTC.
    const shown = new Date(newest.getTime() + 330 * 60_000);
    const month = shown.toLocaleString("en-US", { month: "short", timeZone: "UTC" });
    const hour = String(shown.getUTCHours()).padStart(2, "0");
    await expect(bar.getByText(`${shown.getUTCDate()} ${month}, ${hour}:30 · `)).toBeVisible();
    await expect.poll(() => served.asked.at(-1)?.get("at")).toBe(newest.toISOString());
  });
});
