import { expect, test } from "@playwright/test";
import { createProjectForWorkspace, createTagForWorkspace } from "../fixtures/e2e-auth.ts";
import { pollCurrentRunningEntry } from "../fixtures/e2e-api.ts";
import { mobileChromeDevice } from "../fixtures/mobile-device.ts";
import {
  registerMobileUxUser,
  snap,
  expectNoHorizontalOverflow,
  expectNoSmallTextFields,
} from "./mobile-ux-helpers.ts";

test.use({ ...mobileChromeDevice, viewport: { width: 400, height: 800 } });

test("Me opens the draft on focus and starts with the selected details", async ({ page }) => {
  const { currentWorkspaceId: workspaceId } = await registerMobileUxUser(page, test.info());
  const projectId = await createProjectForWorkspace(page, { workspaceId, name: "OpenTickly" });
  await createTagForWorkspace(page, { workspaceId, name: "Design" });
  await page.addInitScript(() => localStorage.setItem("opentickly:theme", "dark"));
  await page.goto(new URL("/m/me", page.url()).toString());
  const input = page.getByPlaceholder("What are you working on?");
  await input.tap();
  await expect(input).toBeFocused();
  await snap(page, "focus");
  const sheet = page.getByTestId("mobile-timer-draft");
  const expanded = await sheet.isVisible();
  await input.fill("234");
  await snap(page, "typed");
  expect(expanded).toBe(true);
  await expect(page.getByRole("navigation")).toBeHidden();
  await expectNoSmallTextFields(page);
  await expectNoHorizontalOverflow(page);
  await sheet.getByText("Add project").click();
  await page.getByTestId("mobile-project-picker").getByText("OpenTickly").click();
  await sheet.getByText("Add tags").click();
  await page.getByTestId("mobile-tag-picker").getByText("Design").click();
  await page.getByTestId("mobile-tag-picker").getByRole("button", { name: /Close/ }).click();
  await sheet.getByText("Billable", { exact: true }).click();
  await page.setViewportSize({ width: 400, height: 395 });
  await snap(page, "details");
  await expect(sheet.getByTestId("timer-action-button")).toBeInViewport();
  await expectNoHorizontalOverflow(page);
  await sheet.getByTestId("timer-action-button").tap();
  await expect(sheet).toBeHidden();
  expect((await pollCurrentRunningEntry(page)).body).toMatchObject({
    description: "234",
    project_id: projectId,
    tags: ["Design"],
    billable: true,
  });
});

test("shortcuts update the draft, then manual entry saves a stopped interval", async ({ page }) => {
  const { currentWorkspaceId: workspaceId } = await registerMobileUxUser(page, test.info());
  const projectId = await createProjectForWorkspace(page, { workspaceId, name: "Studio" });
  await createTagForWorkspace(page, { workspaceId, name: "Research" });
  const prefs = await page.request.post(new URL("/api/v9/me/preferences", page.url()).toString(), {
    data: {
      keyboard_shortcuts_enabled: true,
      project_shortcut_enabled: true,
      tags_shortcut_enabled: true,
    },
  });
  expect(prefs.ok()).toBe(true);
  await page.goto(new URL("/m/timer", page.url()).toString());
  const input = page.getByPlaceholder("What are you working on?");
  const sheet = page.getByTestId("mobile-timer-draft");
  await page.setViewportSize({ width: 393, height: 852 });
  await input.tap();
  await sheet.getByText("Add time entry").click();
  await input.focus();
  await expect(sheet.getByTestId("mobile-duration-input")).toHaveValue("0:30:00");
  await snap(page, "manual-empty");
  await sheet.getByText("Timer", { exact: true }).click();
  await input.fill("Review @Stu");
  await expect(sheet.getByText("Studio", { exact: true })).toBeVisible();
  await snap(page, "shortcut");
  await input.press("Enter");
  await expect(input).toHaveValue("Review");
  await input.fill("Review #Res");
  await sheet.getByText("Research", { exact: true }).click();
  await expect(input).toHaveValue("Review");
  await sheet.getByText("Add time entry").click();
  await expect(sheet.getByTestId("mobile-duration-input")).toBeVisible();
  await snap(page, "manual");
  const dial = sheet.getByTestId("duration-dial");
  await dial.getByText("15", { exact: true }).click();
  await expect(sheet.getByTestId("mobile-duration-input")).toHaveValue("0:15:00");
  await sheet.getByLabel("Pick start date").fill(new Date().toISOString().slice(0, 10));
  await sheet
    .getByLabel("Pick stop date")
    .fill(new Date(Date.now() - 86400000).toISOString().slice(0, 10));
  await expect(sheet.getByText("Save", { exact: true })).toBeDisabled();
  await sheet.getByTestId("mobile-duration-input").fill("25m");
  await sheet.getByTestId("mobile-duration-input").press("Enter");
  await sheet.getByRole("button", { name: "+5" }).click();
  await expect(sheet.getByTestId("mobile-duration-input")).toHaveValue("0:30:00");
  const saved = page.waitForResponse(
    (r) => r.request().method() === "POST" && r.url().includes("/time_entries?"),
  );
  await sheet.getByText("Save", { exact: true }).click();
  const response = await saved;
  expect(response.ok()).toBe(true);
  expect(await response.json()).toMatchObject({
    description: "Review",
    duration: 1800,
    project_id: projectId,
    tags: ["Research"],
    stop: expect.any(String),
  });
  await expect(input).toHaveValue("");
  await page.reload();
  await input.tap();
  await sheet.getByText("Review", { exact: true }).click();
  await expect(input).toHaveValue("Review");
  await expect(sheet.getByText("Studio")).toBeVisible();
  await input.press("Escape");
  await expect(sheet).toBeHidden();
  await expect(input).toHaveValue("Review");
});

test("composing text and cancelling a picker keep a retryable draft", async ({ page }) => {
  await registerMobileUxUser(page, test.info());
  await page.goto(new URL("/m/me", page.url()).toString());
  const input = page.getByPlaceholder("What are you working on?");
  const sheet = page.getByTestId("mobile-timer-draft");
  let writes = 0;
  await page.context().route("**/time_entries*", async (route) => {
    if (route.request().method() !== "POST") return route.continue();
    writes++;
    return route.fulfill({ status: 400, json: { error: "rejected" } });
  });
  await input.fill("需求确认");
  await input.dispatchEvent("keydown", { key: "Enter", isComposing: true });
  await sheet.getByText("Add project").click();
  await page.getByTestId("mobile-project-picker").getByRole("button", { name: /Close/ }).click();
  await sheet.getByText("Billable", { exact: true }).click();
  expect(writes).toBe(0);
  await sheet.getByTestId("timer-action-button").tap();
  await expect.poll(() => writes).toBe(1);
  await expect(sheet.getByTestId("timer-action-button")).toBeEnabled();
  await expect(input).toHaveValue("需求确认");
  await expect(sheet.getByRole("button", { name: "Billable" })).toHaveAttribute(
    "aria-pressed",
    "true",
  );
});

test("an empty workspace can create and assign a project and tag from the draft", async ({
  page,
}) => {
  await registerMobileUxUser(page, test.info());
  await page.goto(new URL("/m/me", page.url()).toString());
  const input = page.getByPlaceholder("What are you working on?");
  await input.fill("234");
  const sheet = page.getByTestId("mobile-timer-draft");
  await sheet.getByText("Add project").click();
  const projects = page.getByTestId("mobile-project-picker");
  await projects.getByRole("textbox").fill("Launch");
  await projects.getByRole("button", { name: /Create project/ }).click();
  await expect(sheet.getByText("Launch", { exact: true })).toBeVisible();
  await sheet.getByText("Add tags").click();
  const tags = page.getByTestId("mobile-tag-picker");
  await tags.getByRole("textbox").fill("Mobile");
  await tags.getByRole("button", { name: /Create tag/ }).click();
  await expect(tags).toBeHidden();
  await expect(sheet.getByText("Mobile", { exact: true })).toBeVisible();
  await sheet.getByTestId("timer-action-button").click();
  expect((await pollCurrentRunningEntry(page)).body).toMatchObject({
    description: "234",
    project_name: "Launch",
    tags: ["Mobile"],
  });
});

test("Chinese dark mode keeps input and controls accessible above a soft keyboard", async ({
  page,
}) => {
  await registerMobileUxUser(page, test.info());
  const response = await page.request.post(
    new URL("/api/v9/me/preferences", page.url()).toString(),
    { data: { language_code: "zh" } },
  );
  expect(response.ok()).toBe(true);
  await page.addInitScript(() => localStorage.setItem("opentickly:theme", "dark"));
  await page.goto(new URL("/m/me", page.url()).toString());
  const input = page.getByPlaceholder("你在做什么？");
  await input.tap();
  await expect(input).toBeFocused();
  await snap(page, "zh-focus");
  await input.fill("234");
  await snap(page, "zh-typed");
  await page.evaluate(() => {
    Object.defineProperty(window.visualViewport, "height", { value: 390, configurable: true });
    window.visualViewport?.dispatchEvent(new Event("resize"));
  });
  await expect(page.locator("html")).toHaveAttribute("data-keyboard-open", /.*/);
  await expect(input).toBeFocused();
  await expect(page.getByTestId("mobile-timer-draft")).toHaveCSS("height", "390px");
  await snap(page, "zh-keyboard");
  await expectNoHorizontalOverflow(page);
  await expectNoSmallTextFields(page);
  await input.press("Escape");
  await expect(page.getByTestId("mobile-timer-draft")).toBeHidden();
});
