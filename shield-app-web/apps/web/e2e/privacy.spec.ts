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
    await expect(
      page.getByText(
        "Aegis Terra has no accounts and no ads, and nothing it collects can identify you. What you save stays on your device.",
      ),
    ).toBeVisible();
    await expect(page.getByRole("heading", { level: 2 })).toHaveText([
      "Kept in this browser",
      "What our server sees",
      "Others who see your requests",
      "Ask",
      "Notifications",
      "In the iPhone, iPad and Mac apps",
      "Hazard data",
    ]);
    // The Apple apps' crash reports and app-open counts (S3.10), as the owner approved them on 2026-12-19.
    await expect(page.getByText(/^Crash reports, through Sentry:/u)).toBeVisible();
    await expect(page.getByText(/^App-open counts, through PostHog, in the EU:/u)).toBeVisible();
    await expect(page.getByText("You can turn both off in the app’s Settings.")).toBeVisible();
    await expect(page.getByText(/^Ask, the question box, is off\./u)).toBeVisible();
    // The API's daily count (ADR 42): said in full, since the header promises nothing that can identify you.
    await expect(
      page.getByText(/^To know how many people use Aegis Terra, the server counts the browsers/u),
    ).toBeVisible();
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

test("privacy names the models that answer Ask while it is on", async ({ page }) => {
  await page.route("**/v1/agent", (route) =>
    route.fulfill({
      json: {
        providers: [
          { id: "anthropic", model: "claude-haiku-5-5", label: "Claude" },
          { id: "openai", model: "gpt-6-luna", label: "GPT" },
        ],
        defaultProvider: "anthropic",
        limits: {
          messageChars: 2000,
          turnsPerHour: 20,
          turnsPerDay: 60,
          maxSteps: 8,
          turnSeconds: 90,
          retentionHours: 24,
        },
        disclaimer: "Ask explains official sources; it does not replace them.",
      },
    }),
  );
  await page.goto("/privacy");
  await expect(
    page.getByText("The models that answer: Claude, from Anthropic; GPT, from OpenAI. If one fails, the next answers."),
  ).toBeVisible();
  await expect(page.getByText(/keeps a conversation for 24 hours/u)).toBeVisible();
});
