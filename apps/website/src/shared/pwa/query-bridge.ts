/*
 * Connects the app's query cache to the PWA layer:
 * - tells the service worker which account is signed in (cache isolation and
 *   offline-queue ownership),
 * - exposes the running timer to the update policy,
 * - refetches server state after queued offline writes were replayed.
 */
import type { QueryClient } from "@tanstack/react-query";

import { announceAccount } from "./sw-client.ts";
import { onReplaySettled, startSyncStatusTracking } from "./sync-status.ts";
import { setRunningTimerProbe } from "./unsaved-work.ts";

const SESSION_QUERY_HASH = JSON.stringify(["web-session"]);
const CURRENT_TIME_ENTRY_KEY = ["current-time-entry"] as const;

function readAccountId(data: unknown): number | null {
  const id = (data as { user?: { id?: unknown } } | undefined)?.user?.id;
  return typeof id === "number" ? id : null;
}

export function connectQueryClientToPwa(client: QueryClient): void {
  let announcedAccount: number | null = null;

  client.getQueryCache().subscribe((event) => {
    if (event.type !== "updated" || event.query.queryHash !== SESSION_QUERY_HASH) return;
    const accountId = readAccountId(event.query.state.data);
    if (accountId === null || accountId === announcedAccount) return;
    announcedAccount = accountId;
    announceAccount(accountId);
  });

  setRunningTimerProbe(() => {
    const entry = client.getQueryData<unknown>(CURRENT_TIME_ENTRY_KEY);
    return typeof entry === "object" && entry !== null;
  });

  startSyncStatusTracking();
  onReplaySettled(() => {
    void client.invalidateQueries();
  });
}
