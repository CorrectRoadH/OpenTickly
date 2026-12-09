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

export type QueueEntry = {
  request: Request;
  timestamp?: number;
  metadata?: object;
};

export type MutationQueueStore = {
  getAll(): Promise<QueueEntry[]>;
  pushRequest(entry: QueueEntry): Promise<void>;
  shiftRequest(): Promise<QueueEntry | undefined>;
  unshiftRequest(entry: QueueEntry): Promise<void>;
};

export type MutationQueueDeps = {
  fetchRequest: (request: Request) => Promise<Pick<Response, "status">>;
  postStatusToClients: (status: SyncStatus) => Promise<void>;
  queue: MutationQueueStore;
  readCurrentAccount: () => Promise<number | null>;
};

export type MutationQueueController = {
  broadcastSyncStatus: (result: Pick<SyncStatus, "synced" | "rejected">) => Promise<void>;
  countPendingForCurrentAccount: () => Promise<number>;
  plugin: WorkboxPlugin;
  replayMutations: () => Promise<void>;
};

function ownerOf(entry: QueueEntry): number | undefined {
  const accountId = (entry.metadata as OwnerMetadata | undefined)?.accountId;
  return typeof accountId === "number" ? accountId : undefined;
}

export function createMutationQueue({
  fetchRequest,
  postStatusToClients,
  queue,
  readCurrentAccount: readAccount,
}: MutationQueueDeps): MutationQueueController {
  let replayInFlight: Promise<void> | null = null;

  async function countPendingForCurrentAccount(): Promise<number> {
    const currentAccount = await readAccount();
    const entries = await queue.getAll();
    return entries.filter(
      (entry) => resolveQueueOwnership(ownerOf(entry), currentAccount) === "replay",
    ).length;
  }

  async function broadcastSyncStatus(
    result: Pick<SyncStatus, "synced" | "rejected">,
  ): Promise<void> {
    const status: SyncStatus = { pending: await countPendingForCurrentAccount(), ...result };
    await postStatusToClients(status);
  }

  const plugin: WorkboxPlugin = {
    fetchDidFail: async ({ request }) => {
      const accountId = await readAccount();
      // Never queue a write without a known account owner; otherwise it could
      // never be attributed safely across account switches.
      if (accountId === null) return;
      const metadata: OwnerMetadata = { accountId };
      await queue.pushRequest({ request, metadata });
      await broadcastSyncStatus({ synced: 0, rejected: 0 });
    },
  };

  async function replayOnce(): Promise<void> {
    const currentAccount = await readAccount();
    const snapshot = await queue.getAll();
    const hasActionable = snapshot.some(
      (entry) => resolveQueueOwnership(ownerOf(entry), currentAccount) !== "keep",
    );
    if (!hasActionable) {
      await broadcastSyncStatus({ synced: 0, rejected: 0 });
      return;
    }

    let synced = 0;
    let rejected = 0;
    let stopReason: string | null = null;
    let remaining = snapshot.length;

    while (remaining > 0) {
      const entry = await queue.shiftRequest();
      if (!entry) break;
      remaining -= 1;

      const ownership = resolveQueueOwnership(ownerOf(entry), currentAccount);
      if (ownership === "drop") {
        continue;
      }
      if (ownership === "keep") {
        // Persist other accounts' writes back to IndexedDB immediately before
        // any network await so SW termination mid-replay cannot lose them.
        await queue.pushRequest(entry);
        continue;
      }

      let status: number;
      try {
        status = (await fetchRequest(entry.request.clone())).status;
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

    await broadcastSyncStatus({ synced, rejected });
    if (stopReason !== null) {
      // Rejecting keeps the Background Sync registration alive for a retry.
      throw new Error(`Offline mutation replay paused: ${stopReason}`);
    }
  }

  /** Concurrent triggers (sync event + page request) share one replay pass. */
  function replayMutations(): Promise<void> {
    replayInFlight ??= replayOnce().finally(() => {
      replayInFlight = null;
    });
    return replayInFlight;
  }

  return {
    broadcastSyncStatus,
    countPendingForCurrentAccount,
    plugin,
    replayMutations,
  };
}

export function createWorkboxMutationQueue(): MutationQueueController {
  let controller: MutationQueueController;
  const queue = new Queue(MUTATION_QUEUE_NAME, {
    maxRetentionTime: 24 * 60, // minutes
    onSync: () => controller.replayMutations(),
  });
  controller = createMutationQueue({
    fetchRequest: (request) => fetch(request),
    postStatusToClients: async (status) => {
      const clients = await workerScope.clients.matchAll({ type: "window" });
      for (const client of clients) {
        client.postMessage({ type: "SYNC_STATUS", status });
      }
    },
    queue,
    readCurrentAccount,
  });
  return controller;
}
