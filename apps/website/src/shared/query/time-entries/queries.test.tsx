/* @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { expect, it, vi } from "vite-plus/test";

import { sessionQueryKey } from "../web-shell.ts";
import { useTimeEntriesQuery } from "./queries.ts";

const api = vi.hoisted(() => ({ list: vi.fn() }));
vi.mock("../../api/public/track/index.ts", async (original) => ({
  ...(await original<object>()),
  getTimeEntries: api.list,
}));

it.each([
  ["2026-12-01", "2026-12-07", "2026-12-07T23:59:59.999999Z"],
  ["2026-12-31", "2026-12-31", "2026-12-31T23:59:59.999999Z"],
])("includes the last day of %s to %s", async (startDate, endDate, requestedEnd) => {
  const client = new QueryClient();
  client.setQueryData(sessionQueryKey, { current_workspace_id: 1 });
  api.list.mockResolvedValue({ data: [], response: new Response(null, { status: 200 }) });
  const { result, unmount } = renderHook(
    () => useTimeEntriesQuery({ startDate, endDate, workspaceId: 1, refetchInterval: false }),
    {
      wrapper: ({ children }: { children: ReactNode }) => (
        <QueryClientProvider client={client}>{children}</QueryClientProvider>
      ),
    },
  );
  await waitFor(() => expect(result.current.isSuccess).toBe(true));
  expect(api.list.mock.lastCall?.[0].query).toMatchObject({
    start_date: startDate,
    end_date: requestedEnd,
  });
  unmount();
  client.clear();
});
