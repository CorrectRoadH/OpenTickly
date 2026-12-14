import { expect, test } from "@playwright/test";
import { registerE2eUser } from "./fixtures/e2e-auth.ts";

test("French list totals settle at narrow widths and expand again", async ({ page }) => {
  await page.setViewportSize({ width: 1165, height: 850 });
  await registerE2eUser(page, test.info(), {
    email: `timer-density-${Date.now()}@example.com`,
    fullName: "Timer Density",
    password: "secret-pass",
  });
  await expect(page.getByTestId("tracking-timer-page")).toBeVisible();
  await page.getByRole("radio", { name: "List", exact: true }).press("Enter");
  await expect(page.getByRole("radio", { name: "List", exact: true })).toHaveAttribute(
    "aria-checked",
    "true",
  );
  const response = await page.request.post("/api/v9/me/preferences", {
    data: { language_code: "fr" },
  });
  expect(response.ok()).toBe(true);
  await page.reload();
  await expect(page.getByTestId("tracking-timer-page")).toBeVisible();
  const label = page.getByText("Total du jour", { exact: true });
  await expect(label).toBeAttached();
  await page.evaluate(() => document.fonts.ready);
  const bounds = () =>
    label.evaluate(async (el) => {
      const widths = [];
      for (let i = 0; i < 12; i++) {
        await new Promise(requestAnimationFrame);
        widths.push([el.getBoundingClientRect().width, document.documentElement.scrollWidth]);
      }
      return widths;
    });
  await expect
    .poll(() => label.evaluate((el) => el.getBoundingClientRect().width))
    .toBeLessThanOrEqual(1);
  expect((await bounds()).every(([width, scroll]) => width <= 1 && scroll <= 1165)).toBe(true);
  await page.screenshot({ path: test.info().outputPath("compact.png") });
  await page.setViewportSize({ width: 1500, height: 850 });
  await expect
    .poll(() => label.evaluate((el) => el.getBoundingClientRect().width))
    .toBeGreaterThan(1);
  expect((await bounds()).every(([width, scroll]) => width > 1 && scroll <= 1500)).toBe(true);
});
