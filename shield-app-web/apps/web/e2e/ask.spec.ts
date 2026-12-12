import { AxeBuilder } from "@axe-core/playwright";

import { CONVERSATION, DISCLAIMER, field, QUAKE, QUAKE_TITLE, serve, sse, stream } from "./askStub.ts";
import { expect, test } from "./fixtures.ts";

test.describe("ask, desktop", () => {
  test.use({ viewport: { width: 1280, height: 800 } });

  test("is not offered while no model is on", async ({ page }) => {
    await page.route("**/v1/agent", (route) =>
      route.fulfill({ status: 503, json: { error: true, code: "agent_off", reason: "off" } }),
    );
    await page.goto("/map");
    const nav = page.getByRole("navigation", { name: "Sections" });
    await expect(nav.getByRole("link", { name: "Monitor" })).toBeVisible();
    await expect(nav.getByRole("link", { name: "Ask" })).toHaveCount(0);
    await page.goto("/ask");
    await expect(page.getByText("Ask isn’t available right now.")).toBeVisible();
  });

  test("answers with the map's state, keeps only the text after a reset, and cites the event", async ({ page }) => {
    const served = await serve(page);
    await page.goto("/map");
    await page.getByRole("navigation", { name: "Sections" }).getByRole("link", { name: "Ask" }).click();
    await expect(page.getByText("go to Shield’s server and on to Claude")).toBeVisible();
    await page.getByRole("button", { name: "What is happening in this view?" }).click();

    const conversation = page.getByRole("list", { name: "Conversation" });
    await expect(conversation.getByText("One severe earthquake, off Chile.")).toBeVisible();
    await expect(conversation.getByText("A first try")).toHaveCount(0);
    const cited = conversation.getByRole("region", { name: "Events in this answer" });
    await expect(cited.getByRole("button", { name: new RegExp(QUAKE_TITLE, "u") })).toBeVisible();
    await expect(conversation.getByText(DISCLAIMER)).toBeVisible();

    const [first] = served.turns;
    expect(first?.["message"]).toBe("What is happening in this view?");
    expect(first?.["conversationId"]).toBeUndefined();
    expect(first?.["capabilities"]).toStrictEqual([
      "map.fit",
      "map.flyTo",
      "filters.set",
      "layer.set:detections",
      "layer.set:conflicts",
      "layer.set:flights",
      "event.open",
      "country.open",
      "events.highlight",
    ]);
    expect(first?.["context"]).toMatchObject({ projection: expect.any(String), filters: { minimumSeverity: "minor" } });

    await field(page).fill("And nearby?");
    await field(page).press("Enter");
    await expect.poll(() => served.turns.length).toBe(2);
    expect(served.turns[1]?.["conversationId"]).toBe(CONVERSATION);

    await cited
      .getByRole("button", { name: new RegExp(QUAKE_TITLE, "u") })
      .first()
      .click();
    await expect(page).toHaveURL(new RegExp(`event=${QUAKE}`, "u"));
    const results = await new AxeBuilder({ page }).analyze();
    const serious = results.violations.filter((each) => each.impact === "serious" || each.impact === "critical");
    expect(serious.map((each) => each.id)).toStrictEqual([]);

    await page.getByRole("button", { name: "New conversation" }).click();
    await expect(conversation).toHaveCount(0);
    await expect.poll(() => served.cleared).toStrictEqual([CONVERSATION]);
  });

  test("an answer that only moves the map is done, not empty", async ({ page }) => {
    await serve(page, (route) =>
      sse(
        route,
        stream([
          ["action", { type: "map.fit", bbox: [-9.5, 38.6, -9, 38.9] }],
          ["done", { citations: [], provider: "anthropic" }],
        ]),
      ),
    );
    await page.goto("/ask");
    await field(page).fill("Zoom to Lisbon");
    await field(page).press("Enter");
    await expect(page.getByText("Map moved.")).toBeVisible();
  });

  test("says when the turns are spent, and when every model failed", async ({ page }) => {
    let refused = true;
    await serve(page, async (route) => {
      if (refused) {
        refused = false;
        await route.fulfill({
          status: 429,
          headers: { "Retry-After": "720" },
          json: { error: true, code: "turn_limit", reason: "limit" },
        });
        return;
      }
      await sse(route, stream([["error", { code: "unavailable", message: "Every provider failed." }]]));
    });
    await page.goto("/ask");
    await field(page).fill("Anything?");
    await field(page).press("Enter");
    await expect(
      page.getByText("This network has asked as many questions as it can for now. Try again in 12 minutes."),
    ).toBeVisible();
    await page.getByRole("button", { name: "Ask again" }).click();
    await expect(page.getByText("Ask couldn’t reach a model just now. Try again in a moment.")).toBeVisible();
  });

  test("Stop ends a turn that is still answering", async ({ page }) => {
    // The answer never comes: the request stays open until Stop closes it.
    await serve(page, async () => {
      try {
        await page.waitForTimeout(60_000);
      } catch {
        // The page closed with the test.
      }
    });
    await page.goto("/ask");
    await field(page).fill("Slow one");
    await field(page).press("Enter");
    await expect(page.getByText("Thinking…")).toBeVisible();
    await page.getByRole("button", { name: "Stop" }).click();
    await expect(page.getByText("Stopped.")).toBeVisible();
    await expect(page.getByRole("button", { name: "Ask", exact: true })).toBeVisible();
  });
});

test.describe("ask, phone", () => {
  test.use({ viewport: { width: 390, height: 844 }, hasTouch: true });

  test("opens from the sheet's header at full height, and Close goes back to the map", async ({ page }) => {
    await serve(page);
    await page.goto("/map");
    await page.getByRole("link", { name: "Ask", exact: true }).tap();
    await expect(page).toHaveURL(/\/ask/u);
    const handle = page.getByRole("button", { name: /^Resize sheet/u });
    await expect(handle).toHaveAccessibleName(/full height/u);
    await page.getByRole("button", { name: "Are there severe storms right now?" }).tap();
    const conversation = page.getByRole("list", { name: "Conversation" });
    await expect(conversation.getByText("One severe earthquake, off Chile.")).toBeInViewport();
    const results = await new AxeBuilder({ page }).analyze();
    const serious = results.violations.filter((each) => each.impact === "serious" || each.impact === "critical");
    expect(serious.map((each) => each.id)).toStrictEqual([]);
    await page.getByRole("button", { name: "Close" }).tap();
    await expect(page).toHaveURL(/\/map/u);
  });
});
