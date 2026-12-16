import { expect, test } from "@playwright/test";
import { createTimeEntryForWorkspace } from "../fixtures/e2e-auth.ts";
import { mobileChromeDevice } from "../fixtures/mobile-device.ts";
import { registerMobileUxUser, expectNoHorizontalOverflow, snap } from "./mobile-ux-helpers.ts";

test.use({ ...mobileChromeDevice, reducedMotion: "reduce" });

test("entry menu duplicates, favorites and splits without deleting the source", async ({
  page,
}) => {
  const { currentWorkspaceId: workspaceId } = await registerMobileUxUser(page, test.info());
  const now = new Date();
  now.setUTCDate(now.getUTCDate() - 1);
  now.setUTCHours(12, 0, 0, 0);
  await createTimeEntryForWorkspace(page, {
    workspaceId,
    description: "Storyboard",
    start: new Date(now.getTime() - 7200000).toISOString(),
    stop: new Date(now.getTime() - 3600000).toISOString(),
  });
  await page.goto("/m/timer");
  const timer = page.getByTestId("mobile-timer-page");
  await expect(timer).toBeVisible();
  const original = timer.getByRole("button", { name: "Edit Storyboard", exact: true });
  await expect(original).toBeVisible();
  const menu = timer.getByRole("button", { name: "Actions for Storyboard", exact: true });
  await original.hover();
  await page.mouse.down();
  const held = page.getByRole("dialog", { name: "Storyboard", exact: true });
  await expect(held).toBeVisible();
  await page.mouse.up();
  await held.getByRole("button", { name: "Cancel" }).click();
  await expect(held).toBeHidden();
  const box = await original.boundingBox();
  if (!box) throw new Error("Missing timer row");
  for (const distance of [72, -72]) {
    await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
    await page.mouse.down();
    await page.mouse.move(box.x + box.width / 2 + distance, box.y + box.height / 2, { steps: 5 });
    await page.mouse.up();
    const reveal = timer.getByTestId("mobile-entry-reveal");
    await expect(reveal).toHaveAccessibleName(
      distance > 0 ? "Continue Storyboard" : "Actions for Storyboard",
    );
    await expect(held).toBeHidden();
    if (distance > 0) await original.click();
    else {
      await reveal.click();
      await held.getByRole("button", { name: "Cancel" }).click();
    }
    await expect(reveal).toHaveCount(0);
  }
  await menu.press("Enter");
  const sheet = page.getByRole("dialog", { name: "Storyboard", exact: true });
  await expect(sheet).toBeVisible();
  await snap(page, "entry-actions");
  await sheet.getByRole("button", { name: "Duplicate entry" }).click();
  const editor = page.getByTestId("mobile-time-entry-editor");
  await expect(editor.getByLabel("Time entry description")).toHaveValue("Storyboard");
  await expect(editor.getByLabel("Delete this time entry")).toHaveCount(0);
  await editor.getByLabel("Time entry description").fill("Revision");
  await expectNoHorizontalOverflow(page);
  await snap(page, "entry-copy");
  await editor.getByLabel("Save changes").click();
  await expect(editor).toBeHidden();
  const copy = timer.getByRole("button", { name: "Edit Revision", exact: true });
  await expect(copy).toBeVisible();
  await expect(original).toHaveCount(1);
  await menu.click();
  await sheet.getByRole("button", { name: "Add to favorites" }).click();
  await expect(timer.getByRole("button", { name: "Start Storyboard", exact: true })).toBeVisible();
  await original.click();
  await editor.getByLabel("Delete this time entry").click();
  const confirmation = page.getByRole("dialog", { name: "Delete this time entry?" });
  await confirmation.getByRole("button", { name: "Cancel" }).click();
  await expect(confirmation).toBeHidden();
  await editor.getByRole("button", { name: "Split entry" }).click();
  const split = page.getByRole("dialog", { name: "Split entry" });
  await expect(split.getByRole("slider")).toHaveValue("1800");
  await snap(page, "entry-split");
  await split.getByRole("button", { name: "Confirm split" }).click();
  await expect(editor).toBeHidden();
  await expect(original).toHaveCount(2);
  await expect(copy).toHaveCount(1);
  await page.reload();
  await expect(timer).toBeVisible();
  await expect(original).toHaveCount(2);
  await expect(timer.getByText("2:00:00", { exact: true })).toBeVisible();
  await expect(timer.getByText("0:30:00", { exact: true })).toHaveCount(2);
  const times = [];
  for (const index of [0, 1]) {
    await original.nth(index).click();
    const start = editor.getByTestId("mobile-start-time-trigger");
    await expect(start).toBeVisible();
    times.push(await start.innerText());
    await editor.getByRole("button", { name: "Cancel editing" }).click();
  }
  expect(new Set(times).size).toBe(2);
  await snap(page, "entry-split-result");
});
