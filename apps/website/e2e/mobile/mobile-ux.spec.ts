import { expect, test, type Page } from "@playwright/test";

import { createTimeEntryForWorkspace } from "../fixtures/e2e-auth.ts";
import { mobileChromeDevice } from "../fixtures/mobile-device.ts";
import {
  expectNoHorizontalOverflow,
  expectNoSmallTextFields,
  findSmallTapTargets,
  registerMobileUxUser,
  snap,
} from "./mobile-ux-helpers.ts";

/**
 * Mobile UX baseline: no focus zoom, no sideways scroll, edge-to-edge
 * viewport, touch-friendly targets, and a completable track → edit → save
 * flow on a phone-sized touch device (iPhone 13: 390×844, isMobile, hasTouch).
 */
test.use({ ...mobileChromeDevice });

const TABS = [
  { label: "Timer", testId: "mobile-timer-page" },
  { label: "Calendar", testId: "mobile-calendar-page" },
  { label: "Report", testId: "mobile-report-page" },
  { label: "Me", testId: "mobile-me-page" },
] as const;

async function openTab(page: Page, tab: (typeof TABS)[number]) {
  await page.getByRole("navigation").getByRole("link", { name: tab.label, exact: true }).click();
  await expect(page.getByTestId(tab.testId)).toBeVisible();
}

test.describe("Mobile UX baseline", () => {
  test("viewport is edge-to-edge, zoomable, and double-tap zoom is disabled", async ({ page }) => {
    await page.goto("/login");
    await expect(page.getByRole("button", { name: "Log in" })).toBeVisible();

    const viewport = await page.locator('meta[name="viewport"]').getAttribute("content");
    expect(viewport).toContain("viewport-fit=cover");
    expect(viewport).not.toMatch(/user-scalable\s*=\s*(no|0)/);
    expect(viewport).not.toMatch(/maximum-scale\s*=\s*1(\.0)?\b/);

    const touchAction = await page.evaluate(
      () => getComputedStyle(document.documentElement).touchAction,
    );
    expect(touchAction).toBe("manipulation");
  });

  test("login and register forms do not trigger focus zoom or overflow", async ({ page }) => {
    await page.goto("/login");
    await expect(page.getByRole("button", { name: "Log in" })).toBeVisible();
    await expectNoSmallTextFields(page);
    await expectNoHorizontalOverflow(page);
    await snap(page, "login-390");

    await page.goto("/register");
    await expect(page.getByRole("button", { name: "Register" })).toBeVisible();
    await expectNoSmallTextFields(page);
    await expectNoHorizontalOverflow(page);
  });

  test("core mobile pages keep fields >= 16px, targets >= 24px, and no sideways scroll", async ({
    page,
  }) => {
    const session = await registerMobileUxUser(page, test.info());
    const now = Date.now();
    await createTimeEntryForWorkspace(page, {
      description: "mpwa-ux seeded entry",
      start: new Date(now - 2 * 3600_000).toISOString(),
      stop: new Date(now - 3600_000).toISOString(),
      workspaceId: session.currentWorkspaceId,
    });

    await page.goto("/m/timer");
    await expect(page.getByTestId("mobile-timer-page")).toBeVisible();
    await expect(page.getByText("mpwa-ux seeded entry").first()).toBeVisible();

    for (const tab of TABS) {
      await openTab(page, tab);
      await expect(
        page.getByRole("heading", { level: 1, name: tab.label, exact: true }),
      ).toBeVisible();
      await expectNoSmallTextFields(page);
      await expectNoHorizontalOverflow(page);
      expect(await findSmallTapTargets(page, '[data-testid="app-shell"]')).toEqual([]);
      await snap(page, `${tab.testId}-390`);
    }

    // Settings pages reached from the Me tab use the desktop shell on phones.
    for (const settings of [
      { menu: "Profile settings", testId: "profile-page" },
      { menu: "Account settings", testId: "account-page" },
    ]) {
      await openTab(page, TABS[3]);
      await page.getByRole("button", { name: settings.menu }).click();
      await expect(page.getByTestId(settings.testId)).toBeVisible();
      await expectNoSmallTextFields(page);
      await expectNoHorizontalOverflow(page);
      await snap(page, `${settings.testId}-390`);
      await page.goBack();
    }

    await page.goto("/m/timer");
    await expect(page.getByTestId("mobile-timer-page")).toBeVisible();
    await page.getByRole("button", { name: "Edit mpwa-ux seeded entry" }).first().click();
    const editor = page.getByTestId("mobile-time-entry-editor");
    await expect(editor).toBeVisible();
    await expectNoSmallTextFields(page);
    expect(await findSmallTapTargets(page, '[data-testid="mobile-time-entry-editor"]')).toEqual([]);
    await snap(page, "editor-390");

    await editor.getByTestId("mobile-project-trigger").click();
    const picker = page.getByTestId("mobile-project-picker");
    await expect(picker).toBeVisible();
    await expectNoSmallTextFields(page);
    await snap(page, "project-picker-390");
  });

  for (const viewport of [
    { name: "375", width: 375, height: 667 },
    { name: "320", width: 320, height: 640 },
    { name: "landscape", width: 844, height: 390 },
  ]) {
    test(`no horizontal overflow at ${viewport.name}`, async ({ page }) => {
      await page.setViewportSize({ width: viewport.width, height: viewport.height });
      await page.goto("/login");
      await expect(page.getByRole("button", { name: "Log in" })).toBeVisible();
      await expectNoHorizontalOverflow(page);

      await registerMobileUxUser(page, test.info());
      await page.goto("/m/timer");
      await expect(page.getByTestId("mobile-timer-page")).toBeVisible();
      for (const tab of TABS) {
        await openTab(page, tab);
        await expectNoHorizontalOverflow(page);
        if (tab.label === "Calendar" && viewport.name === "landscape") {
          await expect(page.getByTestId("mobile-calendar-empty-hint")).toBeVisible();
          // Keep at least two hour rows (60 px each) visible with the install prompt.
          const grid = page.getByTestId(tab.testId).locator(".overflow-y-auto");
          await expect
            .poll(() => grid.evaluate((el) => el.clientHeight))
            .toBeGreaterThanOrEqual(120);
        }
        await snap(page, `${tab.testId}-${viewport.name}`);
      }
    });
  }

  test("start → stop → open editor → edit description → save stays reachable", async ({ page }) => {
    await registerMobileUxUser(page, test.info());
    await page.goto("/m/timer");
    await expect(page.getByTestId("mobile-timer-page")).toBeVisible();

    const composerBar = page.getByTestId("mobile-composer-bar");
    const composerInput = composerBar.getByPlaceholder("What are you working on?");
    await composerInput.fill("mpwa-ux flow");
    await composerBar.getByTestId("timer-action-button").click();
    await expect(composerBar.getByText("mpwa-ux flow")).toBeVisible();

    await composerBar.getByTestId("timer-action-button").click();
    await expect(composerBar.getByPlaceholder("What are you working on?")).toBeVisible();

    await page.getByRole("button", { name: "Edit mpwa-ux flow", exact: true }).first().click();
    const editor = page.getByTestId("mobile-time-entry-editor");
    await expect(editor).toBeVisible();

    const description = editor.getByLabel("Time entry description");
    await description.fill("mpwa-ux flow edited");
    await expect(description).toBeFocused();

    const save = editor.getByRole("button", { name: "Save changes" });
    await expect(save).toBeInViewport({ ratio: 1 });
    await snap(page, "editor-focused-390");
    await save.click();
    await expect(editor).not.toBeVisible();
    await expect(
      page.getByRole("button", { name: "Edit mpwa-ux flow edited", exact: true }).first(),
    ).toBeVisible();
  });
});
