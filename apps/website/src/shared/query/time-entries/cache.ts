import type { QueryClient } from "@tanstack/react-query";
export const timeEntriesQueryKey = (
  workspaceId: number,
  startDate?: string,
  endDate?: string,
  includeSharing?: boolean,
) =>
  [
    "time-entries",
    workspaceId,
    startDate ?? null,
    endDate ?? null,
    includeSharing ?? false,
  ] as const;
export const currentTimeEntryQueryKey = ["current-time-entry"] as const;
export const recentTimeEntrySuggestionsQueryKey = (workspaceId: number) =>
  ["time-entry-suggestions", workspaceId] as const;

export async function invalidateProjectRollups(client: QueryClient, workspaceId?: number) {
  await client.invalidateQueries({
    queryKey: workspaceId === undefined ? ["projects"] : ["projects", workspaceId],
  });
  await client.invalidateQueries({ queryKey: ["project-detail"] });
  await client.invalidateQueries({ queryKey: ["project-statistics"] });
}

export async function refreshTimeEntries(client: QueryClient, workspaceId?: number) {
  await client.invalidateQueries({ queryKey: ["time-entries"] });
  await client.invalidateQueries({
    queryKey:
      workspaceId === undefined
        ? ["time-entry-suggestions"]
        : recentTimeEntrySuggestionsQueryKey(workspaceId),
  });
  await client.invalidateQueries({ queryKey: currentTimeEntryQueryKey });
  await invalidateProjectRollups(client, workspaceId);
}
