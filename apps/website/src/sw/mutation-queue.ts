/*
 * Offline write queue. A time-entry write that fails at the network layer is
 * stored in IndexedDB with the account that issued it, then replayed when the
 * browser fires `sync`, when the worker starts (browsers without Background
 * Sync), or when a page asks for it (back online, foreground, after login).
 */
import { Queue } from "workbox-background-sync";
import type { WorkboxPlugin } from "workbox-core";

import { MUTATION_QUEUE_NAME, type SyncStatus } from "../shared/pwa/sw-protocol.ts";
import { readCurrentAccount } from "./account-store.ts";
import { classifyReplayResponse, resolveQueueOwnership } from "./routing.ts";

// Typed narrowly so this module type-checks under the app's DOM lib; it only
// ever runs inside the service worker.
type WorkerClientsScope = {
  clients: {
    matchAll(options: {
      type: "window";
    }): Promise<ReadonlyArray<{ postMessage(message: unknown): void }>>;
  };
};
const workerScope = globalThis as unknown as WorkerClientsScope;

type OwnerMetadata = { accountId?: number };
// Workbox does not export its QueueEntry interface.
type QueueEntry = Parameters<Queue["pushRequest"]>[0];

const queue = new Queue(MUTATION_QUEUE_NAME, {
  maxRetentionTime: 24 * 60, // minutes
  onSync: () => replayMutations(),
});

let replayInFlight: Promise<void> | null = null;

export const queueFailedMutationPlugin: WorkboxPlugin = {
  fetchDidFail: async ({ request }) => {
    const accountId = await readCurrentAccount();
    const metadata: OwnerMetadata = accountId === null ? {} : { accountId };
    await queue.pushRequest({ request, metadata });
    await broadcastSyncStatus({ synced: 0, rejected: 0 });
  },
};

function ownerOf(entry: QueueEntry): number | undefined {
  const accountId = (entry.metadata as OwnerMetadata | undefined)?.accountId;
  return typeof accountId === "number" ? accountId : undefined;
}

export async function countPendingForCurrentAccount(): Promise<number> {
  const currentAccount = await readCurrentAccount();
  const entries = await queue.getAll();
  return entries.filter(
    (entry) => resolveQueueOwnership(ownerOf(entry), currentAccount) === "replay",
  ).length;
}

/** Concurrent triggers (sync event + page request) share one replay pass. */
export function replayMutations(): Promise<void> {
  replayInFlight ??= replayOnce().finally(() => {
    replayInFlight = null;
  });
  return replayInFlight;
}

async function replayOnce(): Promise<void> {
  const currentAccount = await readCurrentAccount();
  const otherAccounts: QueueEntry[] = [];
  let synced = 0;
  let rejected = 0;
  let stopReason: string | null = null;

  let entry: QueueEntry | undefined;
  while ((entry = await queue.shiftRequest())) {
    if (resolveQueueOwnership(ownerOf(entry), currentAccount) === "keep") {
      otherAccounts.push(entry);
      continue;
    }

    let status: number;
    try {
      status = (await fetch(entry.request.clone())).status;
    } catch {
      await queue.unshiftRequest(entry);
      stopReason = "network unavailable";
      break;
    }

    const outcome = classifyReplayResponse(status);
    if (outcome === "synced") synced += 1;
    if (outcome === "rejected") rejected += 1;
    if (outcome === "retry-later" || outcome === "auth-required") {
      await queue.unshiftRequest(entry);
      stopReason = `server responded ${status}`;
      break;
    }
  }

  // Writes owned by another account wait until that account signs in again
  // (or expire with maxRetentionTime); they are never sent under this session.
  for (const kept of otherAccounts) {
    await queue.pushRequest(kept);
  }

  await broadcastSyncStatus({ synced, rejected });
  if (stopReason !== null) {
    // Rejecting keeps the Background Sync registration alive for a retry.
    throw new Error(`Offline mutation replay paused: ${stopReason}`);
  }
}

export async function broadcastSyncStatus(
  result: Pick<SyncStatus, "synced" | "rejected">,
): Promise<void> {
  const status: SyncStatus = { pending: await countPendingForCurrentAccount(), ...result };
  const clients = await workerScope.clients.matchAll({ type: "window" });
  for (const client of clients) {
    client.postMessage({ type: "SYNC_STATUS", status });
  }
}
