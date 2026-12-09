import { expect, type Page, type TestInfo } from "@playwright/test";

import { loginE2eUser, registerE2eUser } from "../fixtures/e2e-auth.ts";

export const SCREENSHOT_DIR = process.env.MOBILE_UX_SCREENSHOT_DIR;

export async function registerMobileUxUser(page: Page, testInfo: TestInfo) {
  const email = `mpwa-ux-${testInfo.workerIndex}-${Date.now()}-${Math.random()
    .toString(36)
    .slice(2, 8)}@example.com`;
  const password = "secret-pass";
  await registerE2eUser(page, testInfo, { email, fullName: "Mpwa Ux User", password });
  await page.context().clearCookies();
  return loginE2eUser(page, testInfo, { email, password });
}

type SmallField = { descriptor: string; fontSize: number };

/**
 * Every visible text-entry control must compute to >= 16px on touch devices,
 * otherwise iOS Safari zooms the page when the control receives focus.
 */
export async function findSmallTextFields(page: Page): Promise<SmallField[]> {
  return page.evaluate(() => {
    const nonText = new Set([
      "button",
      "checkbox",
      "color",
      "file",
      "hidden",
      "image",
      "radio",
      "range",
      "reset",
      "submit",
    ]);
    const fields = Array.from(
      document.querySelectorAll<HTMLElement>("input, textarea, select, [contenteditable='true']"),
    ).filter((el) => {
      if (el instanceof HTMLInputElement && nonText.has(el.type)) return false;
      const rect = el.getBoundingClientRect();
      return rect.width > 0 && rect.height > 0;
    });
    return fields
      .map((el) => ({
        descriptor: `${el.tagName.toLowerCase()}[${
          el.getAttribute("aria-label") ?? el.getAttribute("placeholder") ?? el.id ?? ""
        }]`,
        fontSize: Number.parseFloat(getComputedStyle(el).fontSize),
      }))
      .filter((field) => field.fontSize < 16);
  });
}

export async function expectNoSmallTextFields(page: Page): Promise<void> {
  expect(await findSmallTextFields(page)).toEqual([]);
}

export async function expectNoHorizontalOverflow(page: Page): Promise<void> {
  const metrics = await page.evaluate(() => ({
    innerWidth: window.innerWidth,
    scrollWidth: document.documentElement.scrollWidth,
  }));
  expect(metrics.scrollWidth).toBeLessThanOrEqual(metrics.innerWidth);
}

type SmallTarget = { descriptor: string; height: number; width: number };

/**
 * WCAG 2.2 target-size minimum: interactive targets need at least 24x24 CSS px.
 */
export async function findSmallTapTargets(
  page: Page,
  rootSelector: string,
): Promise<SmallTarget[]> {
  return page.evaluate((selector) => {
    const root = document.querySelector(selector);
    if (!root) return [];
    return Array.from(
      root.querySelectorAll<HTMLElement>("button, a[href], [role='switch'], [role='tab']"),
    )
      .map((el) => {
        const rect = el.getBoundingClientRect();
        return {
          descriptor: `${el.tagName.toLowerCase()}[${
            el.getAttribute("aria-label") ?? el.textContent?.trim().slice(0, 30) ?? ""
          }]`,
          height: Math.round(rect.height),
          width: Math.round(rect.width),
        };
      })
      .filter((t) => t.width > 0 && t.height > 0 && (t.width < 24 || t.height < 24));
  }, rootSelector);
}

export async function snap(page: Page, name: string): Promise<void> {
  if (!SCREENSHOT_DIR) return;
  await page.screenshot({ path: `${SCREENSHOT_DIR}/${name}.png` });
}
