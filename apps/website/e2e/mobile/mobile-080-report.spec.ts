import { expect, test } from "@playwright/test";
import { createProjectForWorkspace, createTimeEntryForWorkspace } from "../fixtures/e2e-auth.ts";
import { mobileChromeDevice } from "../fixtures/mobile-device.ts";
import { registerMobileUxUser, expectNoHorizontalOverflow, snap } from "./mobile-ux-helpers.ts";

test.use({ ...mobileChromeDevice, viewport: { width: 320, height: 700 }, reducedMotion: "reduce" });

test("report compares days and opens only the selected project's current month", async ({
  page,
}) => {
  const { currentWorkspaceId: workspaceId } = await registerMobileUxUser(page, test.info());
  const projectId = await createProjectForWorkspace(page, { workspaceId, name: "Design review" });
  for (const [date, hours] of [
    ["2024-02-12", 1],
    ["2024-02-20", 2],
    ["2024-03-10", 3],
  ] as const) {
    await createTimeEntryForWorkspace(page, {
      workspaceId,
      projectId,
      description: "Design",
      start: date + "T10:00:00Z",
      stop: date + "T" + (10 + hours) + ":00:00Z",
    });
  }
  await page.goto("/m/report");
  const report = page.getByTestId("mobile-report-page");
  await expect(report).toBeVisible();
  await report.getByRole("button", { name: "Month", exact: true }).click();
  await report.getByLabel("Report date").fill("2024-02-15");
  const project = report.getByRole("button", { name: /Design review/ });
  await expect(project).toContainText("3:00:00");
  await expect(
    report.getByRole("list", { name: "Daily duration" }).getByRole("listitem"),
  ).toHaveCount(29);
  await expectNoHorizontalOverflow(page);
  await snap(page, "report-month-320");
  await project.press("Enter");
  const detail = report.getByTestId("mobile-report-detail");
  await expect(detail).toContainText("1:00:00");
  await expect(detail).toContainText("2:00:00");
  await detail.scrollIntoViewIfNeeded();
  await snap(page, "report-detail-320");
  await report.getByRole("button", { name: "Next period" }).click();
  await expect(detail).toHaveCount(0);
  await expect(
    report.getByRole("list", { name: "Daily duration" }).getByRole("listitem"),
  ).toHaveCount(31);
  await project.click();
  await expect(detail).toContainText("3:00:00");
  await expect(detail).not.toContainText("1:00:00");
  await expectNoHorizontalOverflow(page);
});
