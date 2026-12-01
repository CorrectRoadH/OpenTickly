import { describe, expect, it } from "vite-plus/test";

import { memberCanViewPath } from "./member-route-access.ts";

const restricted = {
  onlyAdminsMayCreateTags: true,
  onlyAdminsSeeTeamDashboard: true,
};

describe("member page access", () => {
  it("allows tracking, projects, own reports, and account pages", () => {
    for (const path of [
      "/",
      "/timer",
      "/projects/1/list",
      "/workspaces/1/reports/summary",
      "/profile",
    ]) {
      expect(memberCanViewPath(path, restricted)).toBe(true);
    }
  });

  it("rejects direct links to hidden administration pages", () => {
    for (const path of [
      "/overview",
      "/workspaces/1/members",
      "/workspaces/1/clients",
      "/workspaces/1/invoices",
      "/workspaces/1/integrations",
      "/workspaces/1/goals",
      "/workspaces/1/import",
      "/1/settings/general",
      "/workspaces/1/audit-log",
      "/1/projects/2/team",
      "/1/projects/2/dashboard",
      "/workspaces/1/reports/workload",
    ]) {
      expect(memberCanViewPath(path, restricted)).toBe(false);
    }
  });

  it("applies workspace settings to the overview and tags page", () => {
    expect(
      memberCanViewPath("/overview", { ...restricted, onlyAdminsSeeTeamDashboard: false }),
    ).toBe(true);
    expect(
      memberCanViewPath("/workspaces/1/tags", { ...restricted, onlyAdminsMayCreateTags: false }),
    ).toBe(true);
  });
});
