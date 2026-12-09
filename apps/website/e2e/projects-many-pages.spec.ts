import { expect, test } from "@playwright/test";

import { createProjectForWorkspace, loginE2eUser, registerE2eUser } from "./fixtures/e2e-auth.ts";

/*
 * The project list API returns at most 151 projects per page by default.
 * Workspaces with more projects must still see all of them.
 */

const PROJECT_COUNT = 160;

test("Given a workspace with more projects than one API page, when the user searches the projects page, then a project sorted last is found", async ({
  page,
}) => {
  const email = `many-projects-${test.info().workerIndex}-${Date.now()}@example.com`;
  const password = "secret-pass";

  await registerE2eUser(page, test.info(), { email, fullName: "Many Projects User", password });
  await page.context().clearCookies();
  const session = await loginE2eUser(page, test.info(), { email, password });
  const workspaceId = session.currentWorkspaceId;

  await page.evaluate(
    async ({ count, workspaceId }) => {
      for (let index = 0; index < count; index += 1) {
        const response = await fetch(`/api/v9/workspaces/${workspaceId}/projects`, {
          body: JSON.stringify({ name: `Bulk ${String(index).padStart(3, "0")}` }),
          credentials: "include",
          headers: { "Content-Type": "application/json" },
          method: "POST",
        });
        if (!response.ok) throw new Error(`Create project failed with ${response.status}`);
      }
    },
    { count: PROJECT_COUNT, workspaceId },
  );
  await createProjectForWorkspace(page, { name: "Zz last project", workspaceId });

  await page.goto(`/projects/${workspaceId}/list`);
  await expect(page.getByTestId("projects-list")).toBeVisible();
  await page.getByTestId("projects-filter-name").fill("Zz last");
  await expect(page.getByTestId("projects-list")).toContainText("Zz last project");
});
