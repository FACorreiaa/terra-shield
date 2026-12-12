import type { Page, Request } from "@playwright/test";

import { field, QUAKE, serve, sse, stream } from "./askStub.ts";
import { expect, test } from "./fixtures.ts";

/** One turn that applies `actions`, says `words`, and ends. */
function answering(actions: readonly Record<string, unknown>[], words = ""): string {
  return stream([
    ["conversation", { id: "c-actions", provider: "anthropic", model: "claude-haiku-5-5" }],
    ...actions.map((action): [string, unknown] => ["action", action]),
    ...(words === "" ? [] : [["text", { delta: words }] as [string, unknown]]),
    ["done", { citations: [], provider: "anthropic" }],
  ]);
}

async function ask(page: Page, question: string): Promise<void> {
  await field(page).fill(question);
  await field(page).press("Enter");
}

function eventsWith(page: Page, matches: (url: URL) => boolean): Promise<Request> {
  return page.waitForRequest((request) => {
    const url = new URL(request.url());
    return url.pathname === "/v1/events" && matches(url);
  });
}

test.describe("ask actions, desktop", () => {
  test.use({ viewport: { width: 1280, height: 800 } });

  test("an answer that sets the filters says so, and Undo puts them back", async ({ page }) => {
    await serve(page, (route) =>
      sse(
        route,
        answering(
          [{ type: "filters.set", types: ["earthquake"], minimumSeverity: "severe", kinds: undefined }],
          "Showing severe earthquakes.",
        ),
      ),
    );
    await page.goto("/ask");
    const filtered = eventsWith(page, (url) => url.searchParams.get("type") === "earthquake");
    await ask(page, "Only severe earthquakes");
    await filtered;
    const turn = page.locator("[data-ask-turn=done]");
    await expect(turn.getByText("Filters changed")).toBeVisible();
    const chips = page.getByRole("button", { name: /^Remove filter/u });
    await expect(chips).toHaveCount(2);

    await turn.getByRole("button", { name: "Undo" }).click();
    await expect(chips).toHaveCount(0);
    await expect(turn.getByText("Filters changed back.")).toBeVisible();
    await expect(turn.getByRole("button", { name: "Undo" })).toHaveCount(0);
  });

  test("an answer that only switches a layer on is done, and the layer's switch shows it", async ({ page }) => {
    await serve(page, (route) => sse(route, answering([{ type: "layer.set", layer: "detections", on: true }])));
    await page.goto("/ask");
    const heat = page.getByRole("button", { name: "Satellite heat detections" });
    await expect(heat).toHaveAttribute("aria-pressed", "false");
    await ask(page, "Show satellite heat");
    await expect(page.getByText("Map updated.")).toBeVisible();
    await expect(heat).toHaveAttribute("aria-pressed", "true");
  });

  test("a layer this app doesn't have, or a malformed action, does nothing", async ({ page }) => {
    await serve(page, (route) =>
      sse(
        route,
        answering([
          { type: "layer.set", layer: "bases", on: true },
          { type: "filters.set", types: ["conflict"], window: "1y" },
        ]),
      ),
    );
    await page.goto("/ask");
    await ask(page, "Show bases");
    await expect(page.getByText("No answer this time. Try asking another way.")).toBeVisible();
    await expect(page.getByText("Filters changed")).toHaveCount(0);
  });
});

test.describe("ask actions, phone", () => {
  test.use({ viewport: { width: 390, height: 844 }, hasTouch: true });

  test("a highlight brings the sheet down to half height so the ring shows", async ({ page }) => {
    await serve(page, (route) =>
      sse(route, answering([{ type: "events.highlight", ids: [QUAKE] }], "One earthquake off Chile.")),
    );
    await page.goto("/ask");
    const handle = page.getByRole("button", { name: /^Resize sheet/u });
    await expect(handle).toHaveAccessibleName(/full height/u);
    await ask(page, "Anything near Chile?");
    await expect(handle).toHaveAccessibleName(/half height/u);
  });
});
