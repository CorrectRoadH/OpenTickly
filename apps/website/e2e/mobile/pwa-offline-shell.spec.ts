import { expect, test, type Page } from "@playwright/test";

import { mobileChromeDevice } from "../fixtures/mobile-device.ts";

/*
 * Offline app shell. The service worker registers only in production builds,
 * so this spec runs against `vp preview` (or a deployed build) and skips on
 * the dev server, where there is no worker to test.
 */

test.use({ ...mobileChromeDevice });

async function openLoginPage(page: Page): Promise<void> {
  await page.goto("/login");
  await expect(page.getByRole("button", { name: "Log in" })).toBeVisible();
}

async function waitForControllingWorker(page: Page): Promise<void> {
  await page.waitForLoadState("load");
  // Confirm the build actually serves /sw.js (production preview does; Vite dev
  // server does not) before waiting for registerServiceWorker() to register it.
  const hasBuiltWorker = await page.evaluate(async () => {
    if (!("serviceWorker" in navigator)) return false;
    const existing = await navigator.serviceWorker.getRegistration();
    if (existing) return true;
    const response = await fetch("/sw.js", { cache: "no-store" }).catch(() => null);
    const contentType = response?.headers.get("content-type") ?? "";
    return Boolean(response?.ok && contentType.includes("javascript"));
  });
  test.skip(!hasBuiltWorker, "No service worker: run against a production build (vp preview).");
  await expect
    .poll(() =>
      page.evaluate(async () => (await navigator.serviceWorker.getRegistration()) !== undefined),
    )
    .toBe(true);
  // Resolves once the worker has installed (precached) and activated.
  await page.evaluate(async () => {
    await navigator.serviceWorker.ready;
  });
  await expect
    .poll(() => page.evaluate(() => navigator.serviceWorker.controller !== null))
    .toBe(true);
}

test.describe("offline app shell", () => {
  test("a visited user can cold-start app routes offline", async ({ page, context }) => {
    await openLoginPage(page);
    await waitForControllingWorker(page);

    await context.setOffline(true);
    await openLoginPage(page);
    const appRoute = await page.goto("/m/timer");
    expect(appRoute?.fromServiceWorker()).toBe(true);
    await expect(page.locator("#app")).not.toBeEmpty();
    await expect(page).toHaveTitle(/OpenTickly/);
  });

  test("server endpoints and unknown files are never answered with the shell", async ({ page }) => {
    await openLoginPage(page);
    await waitForControllingWorker(page);

    // Whatever the server answers (404, JSON error, its own fallback), the
    // worker must pass it through rather than substituting the cached shell.
    for (const path of ["/definitely-missing.png", "/healthz", "/web/v1/not-a-route"]) {
      const response = await page.goto(path);
      expect(response?.fromServiceWorker(), path).toBe(false);
    }
  });
});
