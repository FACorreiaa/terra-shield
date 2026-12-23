import { AxeBuilder } from "@axe-core/playwright";

import { expect, test } from "./fixtures.ts";

test("support gives a contact address, from the footer, at phone width", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/");
  await page.getByRole("navigation", { name: "Footer" }).getByRole("link", { name: "Support" }).click();
  await expect(page).toHaveURL(/\/support$/u);
  await expect(page.getByRole("heading", { name: "Support", level: 1 })).toBeVisible();
  // The App Store's support URL must lead to a real contact (S4.1).
  await expect(page.getByRole("link", { name: "fernando@facorreia.com" })).toHaveAttribute(
    "href",
    "mailto:fernando@facorreia.com?subject=Aegis%20Terra",
  );
  await expect(page.getByText(/^This address is not for emergencies\./u)).toBeVisible();
  const results = await new AxeBuilder({ page }).analyze();
  expect(results.violations.map((each) => each.id)).toStrictEqual([]);
});
