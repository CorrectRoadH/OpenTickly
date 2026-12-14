/* @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { expect, it, vi } from "vite-plus/test";
import { useReportDetailedEntries } from "./report-detailed-entries.ts";
import { useWorkspaceWeeklyReportQuery } from "./web-shell-workspaces.ts";

const api = vi.hoisted(() => ({ weekly: vi.fn(), detailed: vi.fn() }));
vi.mock("../api/public/reports/index.ts", () => ({
  postReportsApiV3WorkspaceByWorkspaceIdWeeklyTimeEntries: api.weekly,
  postReportsApiV3WorkspaceByWorkspaceIdSearchTimeEntries: api.detailed,
}));
const currentWorkspace = { id: 1, isAdmin: false, limitPublicProjectData: false };
vi.mock("../session/session-context.tsx", () => ({
  useSession: () => ({ currentWorkspace, user: { id: 42 } }),
}));

it("switches Summary and Detailed from team to self and exempts admins", async () => {
  const client = new QueryClient({ defaultOptions: { queries: { staleTime: Infinity } } });
  api.weekly.mockResolvedValue({ data: {} });
  api.detailed.mockResolvedValue({ data: [] });
  const options = { startDate: "2026-12-01", endDate: "2026-12-07" };
  const { rerender, result } = renderHook(
    () => ({
      weekly: useWorkspaceWeeklyReportQuery(1, options),
      detailed: useReportDetailedEntries(1, options, { enabled: true }),
    }),
    {
      wrapper: ({ children }: { children: ReactNode }) => (
        <QueryClientProvider client={client}>{children}</QueryClientProvider>
      ),
    },
  );
  for (const [limited, admin, expected] of [
    [false, false, undefined],
    [true, false, [42]],
    [true, true, undefined],
  ] as const) {
    currentWorkspace.limitPublicProjectData = limited;
    currentWorkspace.isAdmin = admin;
    rerender();
    await waitFor(() => {
      expect(result.current.weekly.isSuccess && result.current.detailed.isSuccess).toBe(true);
      for (const call of [api.weekly, api.detailed])
        expect(call.mock.lastCall?.[0].body.user_ids).toEqual(expected);
    });
  }
  client.clear();
});
