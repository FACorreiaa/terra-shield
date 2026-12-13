import { answering, ask, field, QUAKE_TITLE, serve, sse, said } from "./askStub.ts";
import { chileSummary, stubCountries } from "./countryStubs.ts";
import { expect, test } from "./fixtures.ts";

/** DESIGN.md §10.9: Ask resting, out of reach, closed mid-answer, and what an answer opens. */

test.describe("ask states, desktop", () => {
  test.use({ viewport: { width: 1280, height: 800 } });

  test("while resting it is still offered, and says until when", async ({ page }) => {
    await page.route("**/v1/agent", (route) =>
      route.fulfill({ status: 503, json: { error: true, code: "agent_resting", reason: "resting" } }),
    );
    await page.goto("/map");
    await page.getByRole("navigation", { name: "Sections" }).getByRole("link", { name: "Ask" }).click();
    await expect(page.getByText("Ask is resting until midnight UTC.")).toBeVisible();
    await expect(page.getByRole("region", { name: "Ask" }).getByRole("button", { name: "Retry" })).toHaveCount(0);
  });

  test("out of reach it says so, and Retry asks again", async ({ page }) => {
    await serve(page);
    let down = true;
    await page.route("**/v1/agent", async (route) => {
      if (down) {
        await route.abort("connectionrefused");
        return;
      }
      await route.fallback();
    });
    await page.goto("/ask");
    // The first look at the server waits behind the app's start; slow under load.
    await expect(page.getByText("Ask can’t be reached right now.")).toBeVisible({ timeout: 15_000 });
    down = false;
    await page.getByRole("button", { name: "Retry" }).click();
    await expect(page.getByText("Ask about what’s happening, and the map follows.")).toBeVisible();
    await expect(page.getByText("Ask can’t be reached right now.")).toHaveCount(0);
  });

  test("✕ stops a running answer, and the conversation is there on the way back", async ({ page }) => {
    await serve(page, async () => {
      try {
        await page.waitForTimeout(60_000);
      } catch {
        // The page closed with the test.
      }
    });
    await page.goto("/ask");
    await ask(page, "Slow one");
    await expect(page.getByText("Writing…")).toBeVisible();
    await page.getByRole("button", { name: "Close Ask" }).click();
    await expect(page).toHaveURL(/\/map/u);
    await page.getByRole("navigation", { name: "Sections" }).getByRole("link", { name: "Ask" }).click();
    await expect(page.getByText("Slow one")).toBeVisible();
    await expect(said(page).getByText("Stopped", { exact: true })).toBeVisible();
  });

  test("a country an answer opens stacks over the conversation, and ‹ Ask goes back", async ({ page }) => {
    await stubCountries(page, { CL: chileSummary() });
    await serve(page, (route) => sse(route, answering([{ type: "country.open", iso2: "cl" }], "Here is Chile.")));
    await page.goto("/ask");
    await ask(page, "Show me Chile");
    await expect(page).toHaveURL(/\/ask\?country=CL/u);
    await expect(page.getByRole("heading", { name: /Chile/u })).toBeVisible();
    await page.getByRole("button", { name: "Back to Ask" }).click();
    await expect(page).toHaveURL(/\/ask$/u);
    await expect(page.getByRole("list", { name: "Conversation" }).getByText("Here is Chile.")).toBeVisible();
  });
});

test.describe("ask states, phone", () => {
  test.use({ viewport: { width: 390, height: 844 }, hasTouch: true });

  test("a cited event opens over the conversation, and ‹ Ask goes back to it", async ({ page }) => {
    await serve(page);
    await page.goto("/ask");
    await ask(page, "Anything?");
    const conversation = page.getByRole("list", { name: "Conversation" });
    await conversation
      .getByRole("button", { name: new RegExp(QUAKE_TITLE, "u") })
      .first()
      .tap();
    await expect(page).toHaveURL(/\/ask\?event=/u);
    await page.getByRole("button", { name: "Back to Ask" }).tap();
    await expect(conversation.getByText("One severe earthquake, off Chile.")).toBeVisible();
    await expect(field(page)).toBeVisible();
  });
});
