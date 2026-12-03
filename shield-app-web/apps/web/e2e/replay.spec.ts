import { AxeBuilder } from "@axe-core/playwright";
import type { Page } from "@playwright/test";

import { expect, test } from "./fixtures.ts";

const HOUR_MS = 3_600_000;
const QUAKE = "6f1c2a7e-0000-4000-8000-0000000000d1";
/** On the live map only; its detail answers with the quake's record, which is all the test reads. */
const LATER = "6f1c2a7e-0000-4000-8000-0000000000d2";
const QUAKE_TITLE = "M 6.1 - Replayed";
const LIVE_TITLE = "M 4.0 - Only now";
const STATUS = /^Replay · \d{1,2} [A-Z][a-z]{2}, \d{2}:00 UTC$/u;

function hoursAgo(hours: number): string {
  return new Date(Date.now() - hours * HOUR_MS).toISOString();
}

function quake(id: string, title: string, extra: Record<string, unknown>): Record<string, unknown> {
  return {
    id,
    source: "usgs",
    type: "earthquake",
    kind: "observed",
    status: "active",
    title,
    severityProvisional: false,
    centroid: { latitude: 10, longitude: 10 },
    countries: [],
    observedAt: hoursAgo(80),
    updatedAt: hoursAgo(2),
    fetchedAt: hoursAgo(0),
    attrs: { mag: 6.1 },
    ...extra,
  };
}

interface Served {
  /** Each replay request's query. */
  asked: URLSearchParams[];
  /** Paths asked of the layers replay hides. */
  layers: string[];
  /** What the next replay requests answer instead of a frame. */
  refuse: (answer: { status: number; code: string } | undefined) => void;
}

/** Now: the quake, moderate, and one more. Any past minute: the quake alone, when it was extreme. */
async function stub(page: Page): Promise<Served> {
  const asked: URLSearchParams[] = [];
  const layers: string[] = [];
  const state: { refusal: { status: number; code: string } | undefined } = { refusal: undefined };
  const current = quake(QUAKE, QUAKE_TITLE, { severity: "moderate", sourceSeverity: "PAGER green" });
  const past = { ...current, severity: "extreme", sourceSeverity: "PAGER red", geometryCurrent: true };
  const other = quake(LATER, LIVE_TITLE, {
    severity: "minor",
    centroid: { latitude: 20, longitude: 30 },
  });
  const answer = { clusters: [], truncated: false, generatedAt: hoursAgo(0) };
  await page.route("**/v1/events?**", (route) => route.fulfill({ json: { ...answer, events: [current, other] } }));
  await page.route("**/v1/events/*", (route) =>
    route.fulfill({
      json: {
        ...current,
        geometry: { type: "Point", coordinates: [10, 10] },
        sourceInfo: {
          id: "usgs",
          name: "USGS",
          url: "https://usgs.example",
          license: "Public domain",
          attribution: "USGS",
          pollIntervalSeconds: 60,
          enabled: true,
        },
        revisions: [],
        related: [],
      },
    }),
  );
  await page.route("**/v1/replay?**", (route) => {
    const query = new URL(route.request().url()).searchParams;
    asked.push(query);
    const { refusal } = state;
    return refusal === undefined
      ? route.fulfill({ json: { ...answer, events: [past], asOf: query.get("at") } })
      : route.fulfill({ status: refusal.status, json: { error: true, code: refusal.code, reason: "refused" } });
  });
  page.on("request", (request) => {
    const { pathname } = new URL(request.url());
    if (/\/v1\/(?:fires|aircraft)$/u.test(pathname)) {
      layers.push(pathname);
    }
  });
  return {
    asked,
    layers,
    refuse: (next) => {
      state.refusal = next;
    },
  };
}

/** No serious finding on the page, and none at all in the bar. */
async function expectAccessible(page: Page): Promise<void> {
  const whole = await new AxeBuilder({ page }).analyze();
  const serious = whole.violations.filter((each) => each.impact === "serious" || each.impact === "critical");
  expect(serious.map((each) => each.id)).toStrictEqual([]);
  expect(whole.violations.map((each) => each.id)).not.toContain("landmark-unique");
  const bar = await new AxeBuilder({ page }).include("section[aria-label='Replay controls']").analyze();
  expect(bar.violations.map((each) => each.id)).toStrictEqual([]);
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

    // The radio itself is visually hidden: its label takes the press.
    await page.getByRole("radiogroup", { name: "Replay range" }).getByText("24 h").click();
    await expect(page.getByRole("button", { name: "10 minutes later" })).toBeEnabled();
    expect(served.asked.at(-1)?.get("at")).toBe(fourBack);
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
    await page.getByRole("button", { name: "1 hour earlier" }).click();
    await expect.poll(() => served.asked.length).toBe(2);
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
});
