import { answering, ask, field, QUAKE, serve, sse, said } from "./askStub.ts";
import { expect, test } from "./fixtures.ts";

/** What Ask keeps in step outside its panel, and the ways out of a turn (review of W12). */

const OTHER = "6f1c2a7e-0000-4000-8000-0000000000f9";

test.describe("ask upkeep, desktop", () => {
  test.use({ viewport: { width: 1280, height: 800 } });

  test("a turn refused because Ask is resting turns the field off at once", async ({ page }) => {
    await serve(page, (route) =>
      route.fulfill({ status: 503, json: { error: true, code: "agent_resting", reason: "resting" } }),
    );
    let resting = false;
    await page.route("**/v1/agent", async (route) => {
      if (resting) {
        await route.fulfill({ status: 503, json: { error: true, code: "agent_resting", reason: "resting" } });
        return;
      }
      await route.fallback();
    });
    await page.goto("/ask");
    await expect(field(page)).toBeEnabled();
    resting = true;
    await ask(page, "Anything?");
    const section = page.getByRole("region", { name: "Ask" });
    // The notice over the conversation; the turn's own ending says the same.
    await expect(section.getByRole("status").getByText("Ask is resting until midnight UTC.").first()).toBeVisible();
    await expect(field(page)).toBeDisabled();
  });

  test("two events opened by one answer are one step back", async ({ page }) => {
    await serve(page, (route) =>
      sse(
        route,
        answering(
          [
            { type: "event.open", id: QUAKE },
            { type: "event.open", id: OTHER },
          ],
          "Two events.",
        ),
      ),
    );
    await page.goto("/ask");
    await ask(page, "Open both");
    await expect(page).toHaveURL(new RegExp(`event=${OTHER}`, "u"));
    await page.goBack();
    await expect(page).toHaveURL(/\/ask$/u);
  });

  test("a window resized across the phone width keeps the answer running", async ({ page }) => {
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
    await page.setViewportSize({ width: 390, height: 844 });
    await expect(page.getByRole("button", { name: "Stop" })).toBeVisible();
    await expect(said(page).getByText("Stopped", { exact: true })).toHaveCount(0);
  });

  test("New conversation puts the keyboard in the empty field", async ({ page }) => {
    await serve(page);
    await page.goto("/ask");
    await ask(page, "Anything?");
    await expect(said(page).getByText("One severe earthquake, off Chile.")).toBeVisible();
    await page.getByRole("button", { name: "New conversation" }).click();
    await expect(field(page)).toBeFocused();
  });
});

test.describe("ask upkeep, phone", () => {
  test.use({ viewport: { width: 390, height: 844 }, hasTouch: true });

  test("after Enter sends, the next letter takes the sheet back to full height", async ({ page }) => {
    await serve(page);
    await page.goto("/ask");
    const handle = page.getByRole("button", { name: /^Resize sheet/u });
    await field(page).tap();
    await expect(handle).toHaveAccessibleName(/full height/u);
    await ask(page, "Anything?");
    await expect(handle).toHaveAccessibleName(/half height/u);
    await expect(said(page).getByText("One severe earthquake, off Chile.")).toBeVisible();
    await field(page).pressSequentially("A");
    await expect(handle).toHaveAccessibleName(/full height/u);
  });
});
