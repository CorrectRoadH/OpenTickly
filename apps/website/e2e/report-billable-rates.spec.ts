import { expect, test } from "@playwright/test";
import {
  createProjectForWorkspace,
  readSessionBootstrap,
  registerE2eUser,
} from "./fixtures/e2e-auth.ts";

test("reports show a project rate in the workspace currency without a workspace rate", async ({
  page,
}, testInfo) => {
  await registerE2eUser(page, testInfo, {
    email: `project-rate-${Date.now()}@example.com`,
    fullName: "Rates Owner",
    password: "rates-e2e-pass",
  });
  const { current_workspace_id: workspaceId } = await readSessionBootstrap(page);
  if (!workspaceId) throw new Error("Expected a workspace");
  const projectId = await createProjectForWorkspace(page, { name: "Rated project", workspaceId });
  const workspace = `/api/v9/workspaces/${workspaceId}`;
  const project = `${workspace}/projects/${projectId}`;
  const date = new Date().toISOString().slice(0, 10);

  const settings = await page.request.put(workspace, {
    data: { default_currency: "EUR", default_hourly_rate: 0 },
  });
  expect(settings.ok()).toBeTruthy();
  const updated = await page.request.put(project, {
    data: { billable: true, rate: 100, currency: "EUR" },
  });
  expect(updated.ok()).toBeTruthy();
  expect(await updated.json()).toMatchObject({ rate: 100, currency: "EUR" });

  const entry = await page.request.post(`${workspace}/time_entries`, {
    data: {
      billable: true,
      description: "Rated hour",
      duration: 3600,
      project_id: projectId,
      start: `${date}T10:00:00Z`,
      stop: `${date}T11:00:00Z`,
    },
  });
  expect(entry.ok()).toBeTruthy();

  await page.goto(`/workspaces/${workspaceId}/reports/summary`);
  await expect(page.getByTestId("reports-page")).toBeVisible();
  await expect(page.getByTestId("reports-summary-metrics")).toContainText("€100.00");
  await page.getByRole("link", { name: "Profitability", exact: true }).click();
  await expect(page.getByTestId("reports-profitability-metrics")).toContainText("€100.00");
  await page.screenshot({ path: testInfo.outputPath("project-rate-in-eur.png"), fullPage: true });
});

test("workspace billing settings persist currency and can disable the default rate", async ({
  page,
}, testInfo) => {
  await registerE2eUser(page, testInfo, {
    email: `workspace-rate-${Date.now()}@example.com`,
    fullName: "Billing Owner",
    password: "rates-e2e-pass",
  });
  const { current_workspace_id: workspaceId } = await readSessionBootstrap(page);
  if (!workspaceId) throw new Error("Expected a workspace");

  await page.goto(`/${workspaceId}/settings/billable-rates`);
  await expect(page.getByTestId("billable-rates-section")).toBeVisible();
  const billable = page.getByRole("radio", { name: "Billable", exact: true });
  const nonBillable = page.getByRole("radio", { name: "Non-billable", exact: true });
  const hourlyRate = page.getByRole("textbox", { name: "Hourly Rate" });
  const currency = page.locator("#currency-select");
  const save = async () => {
    const saved = page.waitForResponse(
      (response) =>
        response.request().method() === "PUT" &&
        response.url().endsWith(`/api/v9/workspaces/${workspaceId}`),
    );
    await page.getByRole("button", { name: "Save", exact: true }).click();
    expect((await saved).ok()).toBeTruthy();
  };

  await expect(nonBillable).toBeChecked();
  await billable.check();
  await hourlyRate.fill("42.50");
  await currency.click();
  await page.getByRole("option", { name: "EUR", exact: true }).click();
  await save();
  await expect(page.getByRole("button", { name: "Save", exact: true })).toBeDisabled();
  await page.reload();
  await expect(page.getByTestId("billable-rates-section")).toBeVisible();
  await expect(billable).toBeChecked();
  await expect(hourlyRate).toHaveValue("42.50");
  await expect(currency).toContainText("EUR");
  const savedWorkspace = await page.request.get(`/api/v9/workspaces/${workspaceId}`);
  expect(savedWorkspace.ok()).toBeTruthy();
  expect(await savedWorkspace.json()).toMatchObject({
    default_currency: "EUR",
    default_hourly_rate: 42.5,
  });
  await page.screenshot({ path: testInfo.outputPath("workspace-billing-eur.png") });

  const member = page.getByRole("row").filter({ hasText: "Billing Owner" });
  const rate = member.getByRole("textbox").first();
  const labor = member.getByRole("textbox").last();
  await expect(rate).toHaveValue("0.00");
  await expect(labor).toHaveValue("0.00");
  await rate.fill("95.5");
  await labor.fill("50");
  const results = ["billable_rates", "labor_costs"].map((type) =>
    page.waitForResponse(
      (response) =>
        response.url().endsWith(`/api/v9/workspaces/${workspaceId}/rates`) &&
        response.request().method() === "POST" &&
        response.request().postDataJSON().type === type,
    ),
  );
  await member.getByRole("button", { name: "Save" }).click();
  for (const response of await Promise.all(results)) {
    expect(response.ok()).toBe(true);
    expect(response.request().postDataJSON()).toMatchObject({
      level: "workspace_user",
      mode: "override-all",
    });
  }
  await page.reload();
  await expect(page.getByTestId("billable-rates-section")).toBeVisible();
  await expect(rate).toHaveValue("95.50");
  await expect(labor).toHaveValue("50.00");

  await nonBillable.check();
  await save();
  await expect(page.getByRole("button", { name: "Save", exact: true })).toBeDisabled();
  await page.reload();
  await expect(page.getByTestId("billable-rates-section")).toBeVisible();
  await expect(nonBillable).toBeChecked();
  const workspace = await page.request.get(`/api/v9/workspaces/${workspaceId}`);
  expect(workspace.ok()).toBeTruthy();
  expect(await workspace.json()).toMatchObject({ default_currency: "EUR", default_hourly_rate: 0 });
});

test("project detail edits project, formats team rates in workspace currency, and reports accurate amounts", async ({
  page,
}, testInfo) => {
  await registerE2eUser(page, testInfo, {
    email: `team-rate-${Date.now()}@example.com`,
    fullName: "Team Rate Owner",
    password: "rates-e2e-pass",
  });
  const bootstrap = await readSessionBootstrap(page);
  const workspaceId = bootstrap.current_workspace_id;
  const userId = bootstrap.user?.id;
  if (!workspaceId || !userId) throw new Error("Expected workspace and user");

  const workspace = `/api/v9/workspaces/${workspaceId}`;
  expect(
    (
      await page.request.put(workspace, {
        data: { default_currency: "EUR", default_hourly_rate: 106 },
      })
    ).ok(),
  ).toBeTruthy();

  const projectId = await createProjectForWorkspace(page, {
    name: "EUR Client Project",
    workspaceId,
  });
  expect(
    (
      await page.request.post(`${workspace}/project_users`, {
        data: { manager: true, project_id: projectId, user_id: userId },
      })
    ).ok(),
  ).toBeTruthy();

  // #212: Edit project from the project detail header
  await page.goto(`/${workspaceId}/projects/${projectId}/team`);
  await expect(page.getByRole("heading", { name: "EUR Client Project" })).toBeVisible();
  await page.getByRole("button", { name: "Edit project", exact: true }).click();
  await expect(page.getByTestId("project-editor-dialog")).toBeVisible();
  const nameInput = page.getByRole("textbox", { name: "Project name" });
  await nameInput.fill("EUR Client Project Renamed");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.getByTestId("project-editor-dialog")).toBeHidden();
  await expect(page.getByRole("heading", { name: "EUR Client Project Renamed" })).toBeVisible();

  // #213: Edit member rate on Team tab and verify EUR currency symbol (not $)
  await page.getByRole("button", { name: "Edit rate for Team Rate Owner" }).click();
  await page.getByRole("textbox", { name: "Edit rate for Team Rate Owner" }).fill("100");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  const rateButton = page.getByRole("button", { name: "Edit rate for Team Rate Owner" });
  await expect(rateButton).toContainText("€100.00");
  await expect(rateButton).not.toContainText("$");

  // #214: 33m38s (2018s) at 100 EUR/h => 56.05 EUR (not 0.55 EUR)
  const date = new Date().toISOString().slice(0, 10);
  const start = new Date(`${date}T10:00:00Z`);
  const stop = new Date(start.getTime() + 2018 * 1000);
  expect(
    (
      await page.request.post(`${workspace}/time_entries`, {
        data: {
          billable: true,
          description: "Billable work",
          duration: 2018,
          project_id: projectId,
          start: start.toISOString(),
          stop: stop.toISOString(),
        },
      })
    ).ok(),
  ).toBeTruthy();

  await page.goto(`/workspaces/${workspaceId}/reports/summary`);
  await expect(page.getByTestId("reports-page")).toBeVisible();
  await expect(page.getByTestId("reports-summary-metrics")).toContainText("€56.05");
  await page.screenshot({ path: testInfo.outputPath("team-rate-and-summary-eur.png") });
});
