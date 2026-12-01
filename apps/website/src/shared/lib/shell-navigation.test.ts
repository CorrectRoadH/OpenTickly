import { describe, expect, it } from "vite-plus/test";

import type { SessionBootstrapViewModel } from "../../entities/session/session-bootstrap.ts";
import { shellNavigationItems } from "./shell-navigation.ts";

function session(
  isAdmin: boolean,
  overrides: Record<string, boolean> = {},
): SessionBootstrapViewModel {
  return {
    user: { isInstanceAdmin: false },
    currentWorkspace: {
      id: 1,
      isAdmin,
      role: isAdmin ? "admin" : "member",
      onlyAdminsSeeTeamDashboard: true,
      onlyAdminsMayCreateProjects: true,
      onlyAdminsMayCreateTags: true,
      ...overrides,
    },
  } as SessionBootstrapViewModel;
}

describe("workspace navigation permissions", () => {
  it("shows members only the tracking and assigned-project surfaces", () => {
    const ids = shellNavigationItems(session(false), (key) => key).flatMap((section) =>
      section.items.map((item) => item.id),
    );

    expect(ids).toEqual(["timer", "reports", "projects"]);
  });

  it("respects workspace settings for team activity and tag creation", () => {
    const ids = shellNavigationItems(
      session(false, { onlyAdminsSeeTeamDashboard: false, onlyAdminsMayCreateTags: false }),
      (key) => key,
    ).flatMap((section) => section.items.map((item) => item.id));

    expect(ids).toContain("overview");
    expect(ids).toContain("tags");
    expect(ids).not.toContain("clients");
  });

  it("keeps the administrative sections for workspace admins", () => {
    const ids = shellNavigationItems(session(true), (key) => key).flatMap((section) =>
      section.items.map((item) => item.id),
    );

    expect(ids).toContain("members");
    expect(ids).toContain("integrations");
    expect(ids).toContain("auditLog");
  });
});
