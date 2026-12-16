import { AxeBuilder } from "@axe-core/playwright";
import type { Page } from "@playwright/test";

import { expect, test } from "./fixtures.ts";
import { HOUR_MS, QUAKE_TITLE, STATUS, stub } from "./replayStubs.ts";

/** On the hour, so it is a frame of the bar. */
function twoHoursAgo(): string {
  const hour = Math.floor(Date.now() / HOUR_MS);
  return new Date((hour - 2) * HOUR_MS).toISOString();
}

async function expectAccessible(page: Page): Promise<void> {
  const { violations } = await new AxeBuilder({ page }).analyze();
  const serious = violations.filter((each) => each.impact === "serious" || each.impact === "critical");
  expect(serious.map((each) => each.id)).toStrictEqual([]);
}

test.describe("replay before our record, desktop", () => {
  test.use({ viewport: { width: 1280, height: 800 } });

  test("before our record, says there is none and counts nothing", async ({ page }) => {
    const served = await stub(page);
    served.recordSince(twoHoursAgo());
    await page.goto("/map");
    await page.getByRole("button", { name: "Replay", exact: true }).click();
    const bar = page.getByRole("region", { name: "Replay controls" });
    const summary = page.getByRole("region", { name: "Summary" });
    await expect(page.getByRole("button", { name: QUAKE_TITLE })).toBeVisible();
    await expect(bar.getByText("Areas are shown as they are now.")).toBeVisible();

    await bar.getByRole("slider").fill("0");
    await expect(
      page.getByText(/^Aegis Terra has no record of .+ \d\d:\d\d\. It began recording on .+ \d\d:\d\d\.$/u),
    ).toBeVisible();
    await expect(page.getByText(/No active events/u)).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Zoom out", exact: true })).toHaveCount(1);
    await expect(bar.getByText(/^No record before .+ \d\d:\d\d\.$/u)).toBeVisible();
    await expect(bar.getByRole("slider")).toHaveAttribute("aria-valuetext", /no record of this time$/u);
    await expect(summary).toContainText(/–\s*Observed events/u);
    await expect(page.getByRole("region", { name: "Replay", exact: true })).toContainText(/^Replay–/u);
    await expectAccessible(page);
  });
});

test.describe("replay before our record, phone", () => {
  test.use({ viewport: { width: 390, height: 844 }, hasTouch: true });

  test("with the sheet down, the bar alone says there is no record, on one line", async ({ page }) => {
    const served = await stub(page);
    const begins = twoHoursAgo();
    served.recordSince(begins);
    await page.goto("/map");
    await page.getByRole("button", { name: "Replay", exact: true }).tap();
    const bar = page.getByRole("region", { name: "Replay controls" });
    await expect(page.getByText(STATUS)).toBeVisible();
    await bar.getByRole("slider").fill("0");
    const line = bar.getByText(/^No record before/u);
    await expect(line).toBeVisible();
    const box = await line.boundingBox();
    expect(box?.height).toBeLessThan(22);
    // The slider has settled on it: seven days back, long before the record.
    await expect.poll(() => (served.asked.at(-1)?.get("at") ?? begins) < begins).toBe(true);
    await page.getByRole("button", { name: /^Resize sheet/u }).tap();
    await expect(bar.getByText("No record", { exact: true })).toBeVisible();
    await expectAccessible(page);
  });
});
