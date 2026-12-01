import { describe, expect, it } from "vite-plus/test";

import type { SessionBootstrapViewModel } from "../../entities/session/session-bootstrap.ts";
import { shellNavigationItems, splitShellNavigationSections } from "./shell-navigation.ts";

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

  it("keeps the member Manage section in the primary navigation", () => {
    const sections = shellNavigationItems(session(false), (key) => key);
    const { adminSection, primarySections } = splitShellNavigationSections(sections);

    expect(adminSection).toBeUndefined();
    expect(primarySections.map((section) => section.title)).toEqual([
      "navigation:track",
      "navigation:analyze",
      "navigation:manage",
    ]);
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
    const sections = shellNavigationItems(session(true), (key) => key);
    const ids = sections.flatMap((section) => section.items.map((item) => item.id));

    const { adminSection, primarySections } = splitShellNavigationSections(sections);

    expect(ids).toContain("members");
    expect(ids).toContain("integrations");
    expect(ids).toContain("auditLog");
    expect(adminSection?.items.some((item) => item.id === "settings")).toBe(true);
    expect(
      primarySections.flatMap((section) => section.items.map((item) => item.id)),
    ).not.toContain("settings");
  });
});
