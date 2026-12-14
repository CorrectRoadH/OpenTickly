/* @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { expect, it, vi } from "vite-plus/test";
import { WorkspaceOverviewPage } from "./WorkspaceOverviewPage.tsx";

vi.mock("@tanstack/react-router", () => ({ useNavigate: () => vi.fn() }));
vi.mock("./OverviewWeekChart.tsx", () => ({ OverviewWeekChart: () => null }));
vi.mock("../../shared/session/session-context.tsx", () => ({
  useSession: () => ({ currentWorkspace: { id: 1, isAdmin: false }, user: {} }),
}));
vi.mock("../../shared/query/useUserPreferences.ts", () => ({
  useUserPreferences: () => ({ beginningOfWeek: 1 }),
}));
vi.mock("../../shared/query/web-shell.ts", () => ({
  useProjectsQuery: () => ({}),
  useWorkspaceAllActivitiesQuery: () => ({}),
  useWorkspaceTopActivityQuery: () => ({}),
  useWorkspaceMostActiveQuery: () => ({ data: [{ user_id: 42, duration: 120 }] }),
  useWorkspaceMembersQuery: () => ({}),
  useWorkspaceUsersQuery: () => ({ data: [{ id: 42, fullname: "Ada Lovelace" }] }),
}));

it("renders active teammate names from the directory for members", () => {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <WorkspaceOverviewPage />
    </QueryClientProvider>,
  );
  expect(screen.getByText("Ada Lovelace")).toBeTruthy();
});
