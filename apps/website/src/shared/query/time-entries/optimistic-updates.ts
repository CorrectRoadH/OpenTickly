import type { QueryClient } from "@tanstack/react-query";
import { currentTimeEntryQueryKey } from "./cache.ts";
import type { GithubComTogglTogglApiInternalModelsTimeEntry as TimeEntry } from "../../api/generated/public-track/types.gen.ts";

export function snapshotLists(client: QueryClient) {
  return client.getQueriesData<TimeEntry[]>({ queryKey: ["time-entries"] });
}

type Snapshot = {
  previousLists: ReturnType<typeof snapshotLists>;
  previous?: TimeEntry | null;
};

export function rollbackTimeEntries(client: QueryClient, snapshot: Snapshot | undefined) {
  // Offline writes stay visible until the service worker replays them.
  if (!navigator.onLine || !snapshot) return;
  if (snapshot.previous !== undefined)
    client.setQueryData(currentTimeEntryQueryKey, snapshot.previous);
  for (const [key, data] of snapshot.previousLists) client.setQueryData(key, data);
}
