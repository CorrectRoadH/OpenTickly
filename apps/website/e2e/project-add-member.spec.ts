import { expect, test } from "@playwright/test";

import {
  createProjectForWorkspace,
  readSessionBootstrap,
  registerE2eUser,
} from "./fixtures/e2e-auth.ts";

test("Add member opens member selection and assigns a workspace user", async ({
  page,
}, testInfo) => {
  await registerE2eUser(page, testInfo, {
    email: `project-member-${Date.now()}-${testInfo.workerIndex}@example.com`,
    fullName: "Project Member Owner",
    password: "test-project-member-password",
  });
  const session = await readSessionBootstrap(page);
  const workspaceId = session.current_workspace_id!;
  const projectName = "Member assignment project";
  const projectId = await createProjectForWorkspace(page, { workspaceId, name: projectName });

  await page.goto(`/projects/${workspaceId}/list`);
  await expect(page.getByTestId("projects-page")).toBeVisible();
  await page.getByRole("button", { name: `Actions for ${projectName}` }).click();
  await page.getByRole("menuitem", { name: "Add member" }).click();

  const dialog = page.getByTestId("project-add-member-dialog");
  await expect(dialog).toBeVisible();
  await expect(page.getByTestId("project-editor-dialog")).toHaveCount(0);
  await expect(dialog.getByText("Project Member Owner")).toBeVisible();
  await dialog.getByRole("button", { name: "Add", exact: true }).click();
  await expect(dialog.getByText("Project Member Owner")).toHaveCount(0);

  const response = await page.request.get(
    `/api/v9/workspaces/${workspaceId}/project_users?project_ids=${projectId}`,
  );
  expect(response.ok()).toBeTruthy();
  expect(await response.json()).toEqual([expect.objectContaining({ project_id: projectId })]);
});
