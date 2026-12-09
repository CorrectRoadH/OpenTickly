/*
 * External store for the offline write queue as reported by the service
 * worker. Components read it with useSyncExternalStore; nothing here patches
 * fetch or guesses which requests were queued.
 */
import { useSyncExternalStore } from "react";

import { requestMutationReplay, requestSyncStatus } from "./sw-client.ts";
import { isWorkerToClientMessage, type SyncStatus } from "./sw-protocol.ts";

const EMPTY_STATUS: SyncStatus = { pending: 0, synced: 0, rejected: 0 };

let current: SyncStatus = EMPTY_STATUS;
let publishVersion = 0;
const listeners = new Set<() => void>();
const syncedListeners = new Set<(status: SyncStatus) => void>();
let started = false;

function publish(status: SyncStatus): void {
  publishVersion += 1;
  current = status;
  for (const listener of listeners) listener();
  if (status.synced > 0 || status.rejected > 0) {
    for (const listener of syncedListeners) listener(status);
  }
}

function refresh(): void {
  const versionBefore = publishVersion;
  void requestSyncStatus().then((status) => {
    if (status && publishVersion === versionBefore) publish(status);
  });
}

/**
 * Re-sends queued writes when connectivity or focus returns. Avoids sending a
 * concurrent GET_SYNC_STATUS request while REPLAY_MUTATIONS is in flight, since
 * replayOnce() always broadcasts SYNC_STATUS on completion.
 */
function triggerReplay(): void {
  requestMutationReplay();
}

/** Wires worker messages and connectivity events once per page. */
export function startSyncStatusTracking(): void {
  if (started || typeof window === "undefined" || !("serviceWorker" in navigator)) return;
  started = true;

  navigator.serviceWorker.addEventListener("message", (event: MessageEvent<unknown>) => {
    if (isWorkerToClientMessage(event.data)) publish(event.data.status);
  });
  // Background Sync is missing in Safari and Firefox; replaying when the page
  // comes back online or to the foreground covers those browsers.
  window.addEventListener("online", triggerReplay);
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible" && navigator.onLine) triggerReplay();
  });
  refresh();
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

export function useSyncStatus(): SyncStatus {
  return useSyncExternalStore(
    subscribe,
    () => current,
    () => EMPTY_STATUS,
  );
}

/** Notified after a replay confirmed or rejected writes (e.g. to refetch server state). */
export function onReplaySettled(listener: (status: SyncStatus) => void): () => void {
  syncedListeners.add(listener);
  return () => syncedListeners.delete(listener);
}

export function retryPendingSync(): void {
  triggerReplay();
}
