import { expect, test, type Page } from "@playwright/test";
import { createTimeEntryForWorkspace } from "../fixtures/e2e-auth.ts";
import { mobileChromeDevice } from "../fixtures/mobile-device.ts";
import { registerMobileUxUser, snap } from "./mobile-ux-helpers.ts";

test.use({ ...mobileChromeDevice, timezoneId: "UTC" });

async function openCalendar(page: Page) {
  await page.goto(new URL("/m/calendar", page.url()).toString());
  const calendar = page.getByTestId("mobile-calendar-page");
  await expect(calendar).toBeVisible();
  return calendar;
}

test("hold an empty slot and cancel without a write", async ({ page }, info) => {
  await registerMobileUxUser(page, info);
  const calendar = await openCalendar(page);
  await expect(calendar.getByTestId("mobile-calendar-empty-hint")).toBeVisible();
  const writes: string[] = [];
  page.on("request", (request) => {
    if (request.method() === "POST" && new URL(request.url()).pathname.endsWith("/time_entries"))
      writes.push(request.url());
  });
  const slot = calendar.getByRole("button", { name: "Create entry at 10:00" });
  await slot.hover({ position: { x: 100, y: 15 } });
  await page.mouse.down();
  const editor = page.getByTestId("mobile-time-entry-editor");
  await expect(editor).toBeVisible();
  await page.mouse.up();
  await expect(editor.getByTestId("mobile-start-time-trigger")).toHaveText("10:15");
  await expect(editor.getByTestId("mobile-end-time-trigger")).toHaveText("10:45");
  await snap(page, "calendar-long-press");
  await editor.getByRole("button", { name: "Cancel editing" }).click();
  await expect(editor).toBeHidden();
  await expect(calendar.getByTestId("mobile-calendar-empty-hint")).toBeVisible();
  expect(writes).toEqual([]);
});

test("drag previews both times and saves to the same entry", async ({ page }, info) => {
  const { currentWorkspaceId: workspaceId } = await registerMobileUxUser(page, info);
  const date = new Date().toISOString().slice(0, 10);
  const id = await createTimeEntryForWorkspace(page, {
    workspaceId,
    description: "Review notes",
    start: date + "T10:00:00Z",
    stop: date + "T11:00:00Z",
  });
  const calendar = await openCalendar(page);
  const block = calendar.getByRole("button", { name: "Edit Review notes" });
  await expect(block).toBeVisible();
  await block.evaluate((el) => el.scrollIntoView({ block: "center" }));
  const box = await block.boundingBox();
  if (!box) throw new Error("Missing calendar block");
  const updates: string[] = [];
  page.on("request", (request) => {
    if (request.method() === "PUT" && new URL(request.url()).pathname.includes("/time_entries/"))
      updates.push(new URL(request.url()).pathname);
  });
  await page.mouse.move(box.x + 20, box.y + 20);
  await page.mouse.down();
  await page.mouse.move(box.x + 20, box.y + 80, { steps: 5 });
  await expect(block).toContainText("11:00");
  await snap(page, "calendar-drag");
  await page.mouse.up();
  const editor = page.getByTestId("mobile-time-entry-editor");
  await expect(editor.getByTestId("mobile-start-time-trigger")).toHaveText("11:00");
  await expect(editor.getByTestId("mobile-end-time-trigger")).toHaveText("12:00");
  await snap(page, "calendar-move-preview");
  expect(updates).toEqual([]);
  const saved = page.waitForResponse(
    (r) =>
      r.request().method() === "PUT" && new URL(r.url()).pathname.endsWith("/time_entries/" + id),
  );
  await editor.getByRole("button", { name: "Save changes" }).click();
  expect((await saved).ok()).toBe(true);
  await expect(block).toHaveCSS("top", "660px");
  await snap(page, "calendar-saved");
  expect(updates).toEqual(["/api/v9/workspaces/" + workspaceId + "/time_entries/" + id]);
});

test("a full intervening day is visible, excluding a stop at midnight", async ({ page }, info) => {
  const { currentWorkspaceId: workspaceId } = await registerMobileUxUser(page, info);
  const today = new Date().toISOString().slice(0, 10);
  const midnight = Date.parse(today + "T00:00:00Z");
  const start = new Date(midnight - 9 * 86400000).toISOString();
  await createTimeEntryForWorkspace(page, {
    workspaceId,
    description: "Long session",
    start,
    stop: new Date(midnight + 86400000).toISOString(),
  });
  await createTimeEntryForWorkspace(page, {
    workspaceId,
    description: "Prior session",
    start,
    stop: new Date(midnight).toISOString(),
  });
  const calendar = await openCalendar(page);
  const block = calendar.getByRole("button", { name: "Edit Long session" });
  await expect(block).toBeVisible();
  await expect(block).toHaveCSS("top", "0px");
  await expect(block).toHaveCSS("height", "1440px");
  await expect(calendar.getByRole("button", { name: "Edit Prior session" })).toHaveCount(0);
});
