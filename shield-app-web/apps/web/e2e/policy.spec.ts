import type { Page } from "@playwright/test";

import { expect, test } from "./fixtures.ts";

const POLICY = "content-security-policy";

/** What the page's policy blocked, as the browser reports it. */
function blocked(page: Page): string[] {
  const reports: string[] = [];
  page.on("console", (message) => {
    if (message.text().includes("Content Security Policy")) {
      reports.push(message.text());
    }
  });
  return reports;
}

test.describe("content security policy", () => {
  test("is served with the page, and refuses inline and evaluated scripts", async ({ page }) => {
    const response = await page.goto("/map");
    const policy = response?.headers()[POLICY];
    expect(policy).toContain("script-src 'self';");
    expect(policy).toContain("frame-ancestors 'none'");
  });

  for (const path of [
    "/",
    "/map",
    "/countries",
    "/saved/new",
    "/ask",
    "/sources",
    "/settings",
    "/privacy",
    "/support",
  ]) {
    test(`blocks nothing the app needs on ${path}`, async ({ page }) => {
      const reports = blocked(page);
      await page.goto(path);
      await page.waitForLoadState("networkidle");
      expect(reports).toStrictEqual([]);
    });
  }
});
