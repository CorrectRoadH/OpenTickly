import { expect, test } from "@playwright/test";
import {
  createProjectForWorkspace,
  createTimeEntryForWorkspace,
  readSessionBootstrap,
  registerE2eUser,
} from "./fixtures/e2e-auth.ts";

test.beforeEach(async ({ page }, info) => {
  await registerE2eUser(page, info, {
    email: `summary-${info.workerIndex}-${Date.now()}@example.com`,
    fullName: "Summary Owner",
    password: "summary-pass",
  });
  await expect(page.getByTestId("app-shell")).toBeVisible();
});

test("desktop navigation reclaims space and remembers its state independently of the drawer", async ({
  page,
}, info) => {
  await page.setViewportSize({ width: 1024, height: 800 });
  const main = page.getByTestId("app-shell-main");
  const collapse = page.getByRole("button", { name: "Collapse sidebar" });
  const expand = page.getByRole("button", { name: "Expand sidebar" });
  await expect(main).toHaveCSS("margin-left", "226px");
  await expect(collapse).toHaveAttribute("aria-expanded", "true");
  await collapse.press("Enter");
  await expect(main).toHaveCSS("margin-left", "47px");
  await page.reload();
  await expect(page.getByTestId("tracking-timer-page")).toBeVisible();
  await expect(expand).toHaveAttribute("aria-expanded", "false");
  await expect(page.getByTestId("shell-primary-nav")).toBeHidden();
  await page.screenshot({ path: info.outputPath("collapsed.png") });
  await page.setViewportSize({ width: 1023, height: 800 });
  await expect(main).toHaveCSS("margin-left", "0px");
  await page.getByRole("button", { name: "Toggle menu" }).click();
  await expect(page.getByTestId("shell-primary-nav").filter({ visible: true })).toBeVisible();
  await page.getByRole("button", { name: "Close menu" }).click();
  await page.setViewportSize({ width: 1024, height: 800 });
  await expand.click();
  await expect(main).toHaveCSS("margin-left", "226px");
  await expect(page.getByTestId("shell-primary-nav")).toBeVisible();
});

test("weekly project color reaches the donut and table", async ({ page }, info) => {
  const { current_workspace_id: workspaceId } = await readSessionBootstrap(page);
  if (!workspaceId) throw new Error("Expected a workspace");
  const projectId = await createProjectForWorkspace(page, { name: "Rose", workspaceId });
  const updated = await page.request.put(
    `/api/v9/workspaces/${workspaceId}/projects/${projectId}`,
    { data: { color: "#db2456" } },
  );
  expect(updated.ok()).toBeTruthy();
  const date = new Date().toISOString().slice(0, 10);
  await createTimeEntryForWorkspace(page, {
    workspaceId,
    projectId,
    description: "Rose work",
    start: `${date}T10:00:00Z`,
    stop: `${date}T11:00:00Z`,
  });
  const weekly = page.waitForResponse((response) =>
    response.url().endsWith("/weekly/time_entries"),
  );
  await page.goto(`/workspaces/${workspaceId}/reports/summary`);
  await expect(page.getByTestId("reports-breakdown-table")).toContainText("Rose");
  expect(await (await weekly).json()).toMatchObject({
    report: [{ project_color: "#db2456", project_hex_color: "#db2456" }],
  });
  await expect(page.locator('.recharts-pie-sector path[fill="#db2456"]')).toBeVisible();
  await expect(page.getByTestId("reports-breakdown-table").locator("span.rounded-full")).toHaveCSS(
    "background-color",
    "rgb(219, 36, 86)",
  );
  await page.screenshot({ path: info.outputPath("summary.png"), fullPage: true });
});
