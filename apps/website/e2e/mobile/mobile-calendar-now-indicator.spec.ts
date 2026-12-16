import { expect, test } from "@playwright/test";

import { loginE2eUser, registerE2eUser } from "../fixtures/e2e-auth.ts";
import { mobileChromeDevice } from "../fixtures/mobile-device.ts";

/**
 * Mobile calendar: current-time indicator line position under CJK locales.
 *
 * Regression test for a NaN bug in `MobileCalendarDayTimeline.tsx` —
 * `nowMinutes` is computed by calling `Intl.DateTimeFormat(i18n.language, ...)`
 * with `hour: "2-digit"` and `minute: "2-digit"` on two separate `.format()`
 * passes. Under zh the formatted hour comes back as `"14时"`, so
 * `Number("14时") === NaN`. The indicator's `top` style is `NaN * 60`, and
 * the browser discards the invalid CSS value — React mounts the line at
 * offset 0 instead of the "now" row.
 *
 * Same class of bug previously fixed for entry layout in calendar-layout.ts
 * (b022ca67). The current-time indicator was overlooked there.
 */

test.use({ ...mobileChromeDevice, timezoneId: "UTC" });

test.describe("Mobile calendar: current-time indicator position", () => {
  test("indicator is at the correct hour row under zh locale", async ({ page }) => {
    // Freeze at 14:30 UTC so the expected top is deterministic:
    //   14h30 × 60 px/hour = 870 px.
    await page.clock.install({ time: new Date("2026-04-14T14:30:00Z") });

    // Register + login in en so the auth UI strings match — we only need
    // the component under test (/m/calendar) to render under zh.
    const email = `m-now-${test.info().workerIndex}-${Date.now()}@example.com`;
    const password = "secret-pass";
    await registerE2eUser(page, test.info(), {
      email,
      fullName: "Mobile Now User",
      password,
    });
    await page.context().clearCookies();
    await loginE2eUser(page, test.info(), { email, password });

    const preferences = await page.request.post(
      new URL("/api/v9/me/preferences", page.url()).toString(),
      {
        data: { language_code: "zh" },
      },
    );
    expect(preferences.ok()).toBe(true);
    await page.goto("/m/timer");
    await page.getByRole("link", { name: "日历", exact: true }).click();
    const timeline = page.getByTestId("mobile-calendar-page");
    await expect(timeline.getByRole("button", { name: "在 14:00 创建时间记录" })).toBeVisible();

    const indicator = timeline.locator(".pointer-events-none.border-t-2").first();
    await expect(indicator).toBeVisible();

    const top = await indicator.evaluate((el) => parseFloat((el as HTMLElement).style.top));
    expect(top).toBeGreaterThan(860);
    expect(top).toBeLessThan(880);
  });
});
