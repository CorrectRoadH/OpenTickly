import { expect, test } from "@playwright/test";
import {
  createTimeEntryForWorkspace,
  createProjectForWorkspace,
  createTagForWorkspace,
  createTaskForProject,
} from "../fixtures/e2e-auth.ts";
import { pollCurrentRunningEntry } from "../fixtures/e2e-api.ts";
import { mobileChromeDevice } from "../fixtures/mobile-device.ts";
import { registerMobileUxUser, snap, expectNoHorizontalOverflow } from "./mobile-ux-helpers.ts";

test.use({ ...mobileChromeDevice, viewport: { width: 393, height: 852 } });

test("a numeric description survives the phone redirect and reopening a link preserves the running timer", async ({
  page,
}) => {
  await registerMobileUxUser(page, test.info());
  await page.goto("/timer?description=234");
  await expect(page.getByRole("button", { name: "Stop timer" })).toBeVisible();
  await expect(page).toHaveURL(/\/m\/timer$/);
  const first = (await pollCurrentRunningEntry(page)).body;
  expect(first.description).toBe("234");
  await page.goto("/timer/start?desc=Other");
  await expect(page).toHaveURL(/\/m\/timer$/);
  await page.reload();
  await expect(page.getByRole("button", { name: "Stop timer" })).toBeVisible();
  expect((await pollCurrentRunningEntry(page)).body.id).toBe(first.id);
});

test("copy and QR carry draft details into a new timer without saving the draft", async ({
  page,
}) => {
  const { currentWorkspaceId: workspaceId } = await registerMobileUxUser(page, test.info());
  const projectId = await createProjectForWorkspace(page, { workspaceId, name: "PWA" });
  const taskId = await createTaskForProject(page, { workspaceId, projectId, name: "Layout" });
  const tagId = await createTagForWorkspace(page, { workspaceId, name: "Testing" });
  await page.context().grantPermissions(["clipboard-read", "clipboard-write"]);
  await page.goto("/m/me");
  const input = page.getByPlaceholder("What are you working on?");
  await input.tap();
  const sheet = page.getByTestId("mobile-timer-draft");
  const qr = sheet.getByRole("button", { name: "QR code", exact: true });
  await expect(qr).toBeDisabled();
  await input.fill("设计 & QA + #1");
  await sheet.getByText("Add project").click();
  const picker = page.getByTestId("mobile-project-picker");
  await picker.getByRole("textbox").fill("Layout");
  await picker.getByText("Layout", { exact: true }).click();
  await sheet.getByText("Add tags").click();
  const tags = page.getByTestId("mobile-tag-picker");
  await tags.getByText("Testing").click();
  await tags.getByRole("button", { name: /Close/ }).click();
  await sheet.getByText("Billable", { exact: true }).click();
  await sheet.getByText("Copy start link").click();
  const link = await page.evaluate(() => navigator.clipboard.readText());
  const url = new URL(link);
  expect(url.origin).toBe(new URL(page.url()).origin);
  expect(Object.fromEntries(url.searchParams)).toEqual({
    description: "设计 & QA + #1",
    project_id: String(projectId),
    task_id: String(taskId),
    tag_ids: String(tagId),
    billable: "true",
  });
  await qr.click();
  const panel = page.getByTestId("start-link-qr");
  await expect(panel.locator("svg").first()).toBeVisible();
  await expect(panel.getByRole("textbox")).toHaveValue(link);
  await expectNoHorizontalOverflow(page);
  await snap(page, "qr");
  await page.keyboard.press("Escape");
  await expect(panel).toBeHidden();
  await expect(input).toHaveValue("设计 & QA + #1");
  await page.goto(link);
  await expect(page.getByRole("button", { name: "Stop timer" })).toBeVisible();
  expect((await pollCurrentRunningEntry(page)).body).toMatchObject({
    description: "设计 & QA + #1",
    project_id: projectId,
    task_id: taskId,
    tag_ids: [tagId],
    billable: true,
  });
});

test("the two handles change only their own endpoint, even across an hour", async ({ page }) => {
  const { currentWorkspaceId: workspaceId } = await registerMobileUxUser(page, test.info());
  const last = new Date();
  last.setUTCDate(last.getUTCDate() - 2);
  last.setUTCHours(23, 30, 0, 0);
  await createTimeEntryForWorkspace(page, {
    workspaceId,
    description: "",
    start: new Date(last.getTime() - 60000).toISOString(),
    stop: last.toISOString(),
  });
  await page.goto("/m/me");
  await page.getByPlaceholder("What are you working on?").fill("234");
  const sheet = page.getByTestId("mobile-timer-draft");
  await sheet.getByText("Add time entry").click();
  const start = sheet.getByTestId("dial-start");
  const stop = sheet.getByTestId("dial-stop");
  const duration = sheet.getByTestId("mobile-duration-input");
  await expect(start).toBeVisible();
  await sheet.getByRole("button", { name: /Set to last stop time/ }).click();
  await duration.fill("28m");
  await duration.press("Enter");
  await sheet.getByTestId("duration-dial").scrollIntoViewIfNeeded();
  const box = await sheet.getByTestId("duration-dial").boundingBox();
  const center = await stop.boundingBox();
  if (!box || !center) throw new Error("Missing dial");
  const x = box.x + box.width / 2,
    y = box.y + box.height / 2;
  const dx = center.x + center.width / 2 - x,
    dy = center.y + center.height / 2 - y;
  await page.mouse.move(x + dx, y + dy);
  await page.mouse.down();
  const theta = Math.PI / 15;
  await page.mouse.move(
    x + dx * Math.cos(theta) - dy * Math.sin(theta),
    y + dx * Math.sin(theta) + dy * Math.cos(theta),
    { steps: 6 },
  );
  await page.mouse.up();
  await expect(sheet.getByTestId("mobile-start-time-trigger")).toHaveText("23:30");
  await expect(sheet.getByTestId("mobile-end-time-trigger")).toHaveText("00:00");
  await expect(duration).toHaveValue("0:30:00");
  await snap(page, "dial");
  await start.press("ArrowRight");
  await expect(duration).toHaveValue("0:29:00");
  await stop.press("ArrowRight");
  await expect(duration).toHaveValue("0:30:00");
  await duration.fill("60m");
  await duration.press("Enter");
  await expect(duration).toHaveValue("1:00:00");
  const a = await start.boundingBox(),
    b = await stop.boundingBox();
  if (!a || !b) throw new Error("Missing handles");
  expect(Math.hypot(a.x - b.x, a.y - b.y)).toBeGreaterThanOrEqual(40);
  await start.press("ArrowLeft");
  await expect(duration).toHaveValue("1:01:00");
  await snap(page, "overlap");
});
