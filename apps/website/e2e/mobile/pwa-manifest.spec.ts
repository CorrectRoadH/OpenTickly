import { expect, test, type APIRequestContext, type Page } from "@playwright/test";

import { mobileChromeDevice } from "../fixtures/mobile-device.ts";

/*
 * Installability contract: the manifest the HTML links to, the real pixel
 * size of every icon it declares, the iOS home-screen icon, and theme-color
 * following both the OS scheme and the in-app theme switch.
 */

type ManifestIcon = { src: string; sizes: string; type: string; purpose?: string };
type WebAppManifest = {
  id: string;
  name: string;
  short_name: string;
  start_url: string;
  scope: string;
  display: string;
  orientation?: string;
  theme_color: string;
  background_color: string;
  prefer_related_applications?: boolean;
  icons: ManifestIcon[];
};

// PNG IHDR: width/height at bytes 16-23, colour type at byte 25 (6 = RGBA).
function readPng(buffer: Buffer) {
  expect(buffer.subarray(1, 4).toString("ascii")).toBe("PNG");
  return {
    width: buffer.readUInt32BE(16),
    height: buffer.readUInt32BE(20),
    hasAlphaChannel: buffer[25] === 4 || buffer[25] === 6,
  };
}

async function fetchPng(request: APIRequestContext, url: string) {
  const response = await request.get(url);
  expect(response.status(), url).toBe(200);
  expect(response.headers()["content-type"], url).toContain("image/png");
  return readPng(await response.body());
}

// Page-ready gate: the login form renders once the app (and the dev server's
// module graph) has settled, so follow-up requests are not queued behind it.
async function openLoginPage(page: Page): Promise<void> {
  await page.goto("/login");
  await expect(page.getByRole("button", { name: "Log in" })).toBeVisible();
}

async function linkedHref(page: Page, selector: string): Promise<string> {
  await openLoginPage(page);
  const link = page.locator(selector);
  await expect(link).toHaveCount(1);
  const href = await link.getAttribute("href");
  expect(href, selector).toBeTruthy();
  return href!;
}

async function loadLinkedManifest(page: Page): Promise<WebAppManifest> {
  const href = await linkedHref(page, 'link[rel="manifest"]');
  const response = await page.request.get(href);
  expect(response.status()).toBe(200);
  return (await response.json()) as WebAppManifest;
}

test.use({ ...mobileChromeDevice });

test.describe("PWA manifest and icons", () => {
  test("manifest declares a stable, installable standalone app", async ({ page }) => {
    const manifest = await loadLinkedManifest(page);

    expect(manifest).toMatchObject({
      id: "/",
      name: "OpenTickly",
      short_name: "OpenTickly",
      start_url: "/",
      scope: "/",
      display: "standalone",
      theme_color: "#1b1b1b",
      background_color: "#1b1b1b",
    });
    expect(manifest.prefer_related_applications ?? false).toBe(false);
    // Tablets and landscape phones must be able to rotate the installed app.
    expect(manifest.orientation).toBeUndefined();

    const anySizes = manifest.icons
      .filter((icon) => (icon.purpose ?? "any") === "any")
      .map((icon) => icon.sizes);
    expect(anySizes).toEqual(expect.arrayContaining(["192x192", "512x512"]));
    expect(manifest.icons.some((icon) => icon.purpose === "maskable")).toBe(true);
    // A maskable icon must not double as "any": its safe-zone padding looks wrong unmasked.
    expect(manifest.icons.every((icon) => icon.purpose !== "any maskable")).toBe(true);
  });

  test("every declared icon exists with the declared pixel size", async ({ page }) => {
    const manifest = await loadLinkedManifest(page);

    for (const icon of manifest.icons) {
      const png = await fetchPng(page.request, icon.src);
      expect(`${png.width}x${png.height}`, icon.src).toBe(icon.sizes);
      if (icon.purpose === "maskable") {
        expect(png.hasAlphaChannel, `${icon.src} is full-bleed`).toBe(false);
      }
    }
  });

  test("iOS home-screen icon is an opaque 180x180 PNG", async ({ page }) => {
    const href = await linkedHref(page, 'link[rel="apple-touch-icon"][sizes="180x180"]');

    const png = await fetchPng(page.request, href);
    expect(png).toEqual({ width: 180, height: 180, hasAlphaChannel: false });
  });
});

test.describe("theme-color", () => {
  const themeColors = (page: Page) => page.locator('meta[name="theme-color"]');

  test("ships one theme-color per OS colour scheme", async ({ page }) => {
    await page.emulateMedia({ colorScheme: "light" });
    await openLoginPage(page);

    await expect(themeColors(page)).toHaveCount(2);
    await expect(themeColors(page).nth(0)).toHaveAttribute(
      "media",
      "(prefers-color-scheme: light)",
    );
    await expect(themeColors(page).nth(0)).toHaveAttribute("content", "#f7f7f8");
    await expect(themeColors(page).nth(1)).toHaveAttribute("media", "(prefers-color-scheme: dark)");
    await expect(themeColors(page).nth(1)).toHaveAttribute("content", "#1b1b1b");
  });

  test("follows an explicit in-app theme regardless of the OS scheme", async ({ page }) => {
    await page.emulateMedia({ colorScheme: "light" });
    await page.addInitScript(() => localStorage.setItem("opentickly:theme", "dark"));
    await openLoginPage(page);

    await expect(themeColors(page).nth(0)).toHaveAttribute("content", "#1b1b1b");
    await expect(themeColors(page).nth(1)).toHaveAttribute("content", "#1b1b1b");
  });

  test("declares iOS standalone metadata", async ({ page }) => {
    await openLoginPage(page);

    await expect(page.locator('meta[name="apple-mobile-web-app-capable"]')).toHaveAttribute(
      "content",
      "yes",
    );
    await expect(page.locator('meta[name="apple-mobile-web-app-title"]')).toHaveAttribute(
      "content",
      "OpenTickly",
    );
    await expect(
      page.locator('meta[name="apple-mobile-web-app-status-bar-style"]'),
    ).toHaveAttribute("content", "default");
  });
});
