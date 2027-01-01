import { traceOperation } from "@opentickly/monitoring/operations";
import { useQuery, useQueryClient } from "@tanstack/react-query";

import { unwrapWebApiResult } from "../../api/web-client.ts";
import { getCurrentTimeEntry, getTimeEntries } from "../../api/public/track/index.ts";
import { listRecentWorkspaceTimeEntrySuggestions, updateWebSession } from "../../api/web/index.ts";

import { addCalendarDays } from "../../lib/calendar-date.ts";
import { sessionQueryKey } from "../web-shell.ts";
import {
  timeEntriesQueryKey,
  currentTimeEntryQueryKey,
  recentTimeEntrySuggestionsQueryKey,
} from "./cache.ts";
import { searchItemToTrackTimeEntry } from "./mappers.ts";
async function ensureTimeEntriesWorkspaceScope(
  queryClient: ReturnType<typeof useQueryClient>,
  workspaceId: number,
) {
  const session = queryClient.getQueryData<{ current_workspace_id?: number }>(sessionQueryKey);
  if (session?.current_workspace_id === workspaceId) return;

  const updated = await unwrapWebApiResult(
    updateWebSession({
      body: {
        workspace_id: workspaceId,
      },
    }),
  );
  queryClient.setQueryData(sessionQueryKey, updated);
}

export function useTimeEntriesQuery(options: {
  refetchInterval?: number | false;
  enabled?: boolean;
  endDate: string;
  includeSharing?: boolean;
  startDate: string;
  workspaceId: number;
}) {
  const queryClient = useQueryClient();

  return useQuery({
    enabled: options.enabled ?? true,
    queryFn: async () =>
      traceOperation("time_entry.list", async (context) => {
        await ensureTimeEntriesWorkspaceScope(queryClient, options.workspaceId);
        return context.run(() =>
          unwrapWebApiResult(
            getTimeEntries({
              query: {
                end_date: addCalendarDays(options.endDate, 1),
                include_sharing: options?.includeSharing,
                meta: true,
                start_date: options?.startDate,
              },
            }),
          ),
        );
      }),
    queryKey: timeEntriesQueryKey(
      options.workspaceId,
      options.startDate,
      options.endDate,
      options.includeSharing,
    ),
    refetchInterval: options.refetchInterval ?? 30_000,
  });
}

export function useCurrentTimeEntryQuery() {
  return useQuery({
    queryFn: () =>
      traceOperation("time_entry.list", () => unwrapWebApiResult(getCurrentTimeEntry())),
    queryKey: currentTimeEntryQueryKey,
    retry: false,
    refetchInterval: 30_000,
  });
}

export function useRecentTimeEntrySuggestionsQuery(workspaceId: number) {
  return useQuery({
    queryFn: async () => {
      const result = await unwrapWebApiResult(
        listRecentWorkspaceTimeEntrySuggestions({
          path: { workspace_id: workspaceId },
        }),
      );
      return result.entries.map(searchItemToTrackTimeEntry);
    },
    queryKey: recentTimeEntrySuggestionsQueryKey(workspaceId),
    staleTime: 5_000,
    refetchInterval: 30_000,
  });
}
