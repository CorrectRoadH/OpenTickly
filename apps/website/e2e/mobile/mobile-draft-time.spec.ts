import { expect, test } from "@playwright/test";
import { createTimeEntryForWorkspace } from "../fixtures/e2e-auth.ts";
import { mobileChromeDevice } from "../fixtures/mobile-device.ts";
import { registerMobileUxUser, snap, expectNoHorizontalOverflow } from "./mobile-ux-helpers.ts";

test.use({ ...mobileChromeDevice, viewport: { width: 393, height: 852 } });

test("uses the last unnamed stop and rounds across midnight without losing either mode", async ({
  page,
}) => {
  const { currentWorkspaceId: workspaceId } = await registerMobileUxUser(page, test.info());
  const end = new Date();
  end.setUTCHours(0, 0, 0, 0);
  end.setUTCDate(end.getUTCDate() - 1);
  const last = new Date(end.getTime() - 23 * 60000);
  await createTimeEntryForWorkspace(page, {
    workspaceId,
    description: "",
    start: new Date(last.getTime() - 60000).toISOString(),
    stop: last.toISOString(),
  });
  await page.goto(new URL("/m/me", page.url()).toString());
  const sheet = page.getByTestId("mobile-timer-draft");
  const input = page.getByPlaceholder("What are you working on?");
  await input.fill("Review");
  const previous = sheet.getByRole("button", { name: /Set to last stop time/ });
  await previous.click();
  await expect(sheet.getByTestId("mobile-start-time-trigger")).toHaveText("23:37");
  await sheet.getByText("Add time entry").click();
  await previous.click();
  const duration = sheet.getByTestId("mobile-duration-input");
  await duration.fill("21m");
  await duration.press("Enter");
  await sheet.getByText("Round stop time").click();
  await snap(page, "round-stop");
  await sheet.getByRole("button", { name: /^5 minutes 00:00/ }).click();
  await expect(sheet.getByLabel("Pick stop date")).toHaveValue(end.toISOString().slice(0, 10));
  await expect(duration).toHaveValue("0:23:00");
  await sheet.getByText("Timer", { exact: true }).click();
  await expect(sheet.getByTestId("mobile-start-time-trigger")).toHaveText("23:37");
  await sheet.getByText("Add time entry").click();
  await expect(duration).toHaveValue("0:23:00");
  await sheet.getByText("Round duration").click();
  await sheet.getByRole("button", { name: /^5 minutes 0:25:00/ }).click();
  await expect(duration).toHaveValue("0:25:00");
  await snap(page, "rounded");
  const saved = page.waitForResponse(
    (r) => r.request().method() === "POST" && r.url().includes("/time_entries?"),
  );
  await sheet.getByText("Save", { exact: true }).click();
  const record = await (await saved).json();
  expect(Date.parse(record.start)).toBe(last.getTime());
  expect(Date.parse(record.stop)).toBe(end.getTime() + 120000);
  expect(record.duration).toBe(1500);
});

test("no prior record and short intervals stay safe on narrow screens", async ({ page }) => {
  await registerMobileUxUser(page, test.info());
  await page.setViewportSize({ width: 320, height: 600 });
  await page.goto(new URL("/m/timer", page.url()).toString());
  await page.getByPlaceholder("What are you working on?").tap();
  const sheet = page.getByTestId("mobile-timer-draft");
  await expect(sheet.getByRole("button", { name: /Set to last stop time/ })).toBeDisabled();
  await sheet.getByText("Add time entry").click();
  const duration = sheet.getByTestId("mobile-duration-input");
  await duration.fill("1m");
  await duration.press("Enter");
  await sheet.getByText("Round duration").click();
  await expect(sheet.getByRole("button", { name: /^5 minutes/ })).toBeDisabled();
  await expectNoHorizontalOverflow(page);
  await expect(duration).toHaveValue("0:01:00");
});

test("Chinese draft skips future stops and previews the time before applying", async ({ page }) => {
  const { currentWorkspaceId: workspaceId } = await registerMobileUxUser(page, test.info());
  const prefs = await page.request.post(new URL("/api/v9/me/preferences", page.url()).toString(), {
    data: { language_code: "zh" },
  });
  expect(prefs.ok()).toBe(true);
  await page.addInitScript(() => localStorage.setItem("opentickly:theme", "dark"));
  const past = new Date(Date.now() - 3600000);
  past.setUTCMinutes(12, 0, 0);
  for (const stop of [past, new Date(Date.now() + 600000)]) {
    await createTimeEntryForWorkspace(page, {
      workspaceId,
      description: "",
      start: new Date(stop.getTime() - 60000).toISOString(),
      stop: stop.toISOString(),
    });
  }
  await page.goto(new URL("/m/me", page.url()).toString());
  const sheet = page.getByTestId("mobile-timer-draft");
  await page.getByPlaceholder("你在做什么？").fill("234");
  await sheet.getByText("添加时间条目").click();
  await sheet.getByRole("button", { name: /使用上次结束时间/ }).click();
  const duration = sheet.getByTestId("mobile-duration-input");
  await duration.fill("25m");
  await duration.press("Enter");
  await expect(sheet.getByTestId("mobile-start-time-trigger")).toHaveText(
    past.toISOString().slice(11, 16),
  );
  await sheet.getByText("结束时间取整").click();
  await expect(duration).toHaveValue("0:25:00");
  await snap(page, "zh-round");
  await sheet.getByRole("button", { name: /^5 分钟/ }).click();
  await expect(duration).toHaveValue("0:23:00");
  await snap(page, "zh-result");
});
