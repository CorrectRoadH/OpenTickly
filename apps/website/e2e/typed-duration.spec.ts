import { expect, test } from "@playwright/test";

import { createTimeEntryForWorkspace, loginE2eUser, registerE2eUser } from "./fixtures/e2e-auth.ts";
import { expectedDuration } from "./fixtures/e2e-format.ts";

/*
 * Durations can be typed instead of set through start and stop times, in the
 * entry editor and in the manual entry bar.
 */

const ENTRY_DESCRIPTION = "Typed duration entry";

test.describe("Story: type a duration instead of start and stop times", () => {
  let workspaceId: number;

  test.beforeEach(async ({ page }) => {
    const email = `typed-duration-${test.info().workerIndex}-${Date.now()}@example.com`;
    const password = "secret-pass";

    await registerE2eUser(page, test.info(), {
      email,
      fullName: "Typed Duration User",
      password,
    });

    await page.context().clearCookies();
    const session = await loginE2eUser(page, test.info(), { email, password });
    workspaceId = session.currentWorkspaceId;
  });

  test("Given a stopped entry, when the user types 25m as its duration in the editor and saves, then the list shows 0:25:00", async ({
    page,
  }) => {
    const today = new Date().toISOString().slice(0, 10);
    await createTimeEntryForWorkspace(page, {
      description: ENTRY_DESCRIPTION,
      start: `${today}T10:00:00Z`,
      stop: `${today}T10:30:00Z`,
      workspaceId,
    });

    await page.reload();
    await expect(page.getByTestId("tracking-timer-page")).toBeVisible();
    await page.getByRole("radio", { name: "List" }).click();
    const listView = page.getByTestId("timer-list-view");
    await expect(listView.getByText(ENTRY_DESCRIPTION)).toBeVisible();
    await expect(listView.getByText(expectedDuration(30 * 60)).first()).toBeVisible();

    await page
      .getByRole("button", { name: `Edit ${ENTRY_DESCRIPTION}` })
      .first()
      .click();
    const dialog = page.getByTestId("time-entry-editor-dialog");
    await expect(dialog).toBeVisible();

    const durationInput = dialog.getByTestId("time-entry-editor-duration");
    await expect(durationInput).toHaveValue(expectedDuration(30 * 60));
    await durationInput.fill("25m");
    await durationInput.press("Enter");
    await expect(durationInput).toHaveValue(expectedDuration(25 * 60));

    const saveResponse = page.waitForResponse(
      (resp) => resp.url().includes("/time_entries/") && resp.request().method() === "PUT",
    );
    await dialog.getByRole("button", { name: "Save" }).click();
    await saveResponse;
    await expect(dialog).not.toBeVisible();

    await expect(listView.getByText(expectedDuration(25 * 60)).first()).toBeVisible();
  });

  test("Given manual mode, when the user types a description, then 10m in the duration field and presses Enter, then a 10-minute entry ending now is created", async ({
    page,
  }) => {
    await page.evaluate(() => {
      localStorage.setItem("opentoggl:user-prefs:timer-input-mode", "manual");
    });
    await page.reload();
    await expect(page.getByTestId("tracking-timer-page")).toBeVisible();
    await expect(page.getByTestId("manual-mode-composer")).toBeVisible();

    // The list view only renders once the workspace has an entry.
    await page.getByRole("radio", { name: "List" }).click();
    const listView = page.getByTestId("timer-list-view");

    const createResponse = page.waitForResponse(
      (resp) => resp.url().includes("/time_entries") && resp.request().method() === "POST",
    );
    await page.getByPlaceholder("What are you working on?").fill("Typed in the bar");
    const durationInput = page.getByTestId("manual-duration");
    await durationInput.fill("10m");
    await durationInput.press("Enter");
    const created = await (await createResponse).json();

    expect(created.description).toBe("Typed in the bar");
    expect(created.duration).toBe(600);
    expect(Math.abs(Date.parse(created.stop) - Date.now())).toBeLessThan(2 * 60_000);
    await expect(listView.getByText(expectedDuration(10 * 60)).first()).toBeVisible();
  });
});
