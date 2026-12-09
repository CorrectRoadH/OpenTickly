import { describe, expect, it, vi } from "vite-plus/test";

import type { SyncStatus } from "../shared/pwa/sw-protocol.ts";
import { createMutationQueue, type MutationQueueStore, type QueueEntry } from "./mutation-queue.ts";

function makeInMemoryQueue(initial: QueueEntry[] = []) {
  const items: QueueEntry[] = [...initial];
  const store: MutationQueueStore = {
    getAll: async () => [...items],
    pushRequest: async (entry) => {
      items.push(entry);
    },
    shiftRequest: async () => items.shift(),
    unshiftRequest: async (entry) => {
      items.unshift(entry);
    },
  };
  return { items, store };
}

function makeRequest(id: string): Request {
  return new Request(`https://app.example/api/v9/workspaces/1/time_entries/${id}`, {
    method: "POST",
  });
}

describe("createMutationQueue", () => {
  it("does not queue offline writes when no account is signed in", async () => {
    const { items, store } = makeInMemoryQueue();
    const statuses: SyncStatus[] = [];
    const controller = createMutationQueue({
      fetchRequest: vi.fn(),
      postStatusToClients: async (s) => {
        statuses.push(s);
      },
      queue: store,
      readCurrentAccount: async () => null,
    });

    await controller.plugin.fetchDidFail!({
      error: new Error("offline"),
      event: {} as never,
      originalRequest: makeRequest("anon"),
      request: makeRequest("anon"),
      state: {},
    });

    expect(items).toHaveLength(0);
    expect(statuses).toEqual([]);
  });

  it("tags queued writes with the current account and never replays User A or ownerless writes under User B", async () => {
    let currentAccount: number | null = 7;
    const { items, store } = makeInMemoryQueue([
      // Legacy untagged/ownerless entry
      { request: makeRequest("ownerless"), metadata: {} },
    ]);
    const fetchedUrls: string[] = [];
    const statuses: SyncStatus[] = [];

    const controller = createMutationQueue({
      fetchRequest: async (req) => {
        fetchedUrls.push(req.url);
        return { status: 200 };
      },
      postStatusToClients: async (s) => {
        statuses.push(s);
      },
      queue: store,
      readCurrentAccount: async () => currentAccount,
    });

    // User A fails a write offline.
    await controller.plugin.fetchDidFail!({
      error: new Error("offline"),
      event: {} as never,
      originalRequest: makeRequest("user-a-1"),
      request: makeRequest("user-a-1"),
      state: {},
    });

    // User A signs out and User B signs in.
    currentAccount = 8;
    await controller.replayMutations();

    expect(fetchedUrls).toEqual([]);
    // Ownerless entry was dropped; User A's entry stayed safely queued.
    expect(items).toHaveLength(1);
    expect(items[0]?.request.url).toContain("user-a-1");
    expect((items[0]?.metadata as { accountId?: number })?.accountId).toBe(7);

    // User A signs back in and replays their own entry.
    currentAccount = 7;
    await controller.replayMutations();

    expect(fetchedUrls).toEqual(["https://app.example/api/v9/workspaces/1/time_entries/user-a-1"]);
    expect(items).toHaveLength(0);
    expect(statuses.at(-1)).toEqual({ pending: 0, synced: 1, rejected: 0 });
  });

  it("persists other accounts' entries before awaiting fetch so mid-replay termination loses nothing", async () => {
    const { items, store } = makeInMemoryQueue([
      { request: makeRequest("user-a-1"), metadata: { accountId: 7 } },
      { request: makeRequest("user-b-1"), metadata: { accountId: 8 } },
      { request: makeRequest("user-a-2"), metadata: { accountId: 7 } },
    ]);

    let itemsDuringFetch: string[] = [];
    const controller = createMutationQueue({
      fetchRequest: async (req) => {
        expect(req.url).toContain("user-b-1");
        // Snapshot the persisted queue while fetch() is in flight (before it settles).
        itemsDuringFetch = items.map((entry) => entry.request.url);
        return { status: 200 };
      },
      postStatusToClients: async () => {},
      queue: store,
      readCurrentAccount: async () => 8,
    });

    await controller.replayMutations();

    // Both of User A's entries were already persisted in the queue during User B's fetch.
    expect(itemsDuringFetch).toEqual([
      "https://app.example/api/v9/workspaces/1/time_entries/user-a-2",
      "https://app.example/api/v9/workspaces/1/time_entries/user-a-1",
    ]);
    // After replay finishes, both of User A's entries remain in order.
    expect(items.map((entry) => entry.request.url)).toEqual([
      "https://app.example/api/v9/workspaces/1/time_entries/user-a-1",
      "https://app.example/api/v9/workspaces/1/time_entries/user-a-2",
    ]);
  });

  it("re-queues retryable responses and drops rejected 4xx responses", async () => {
    const { items, store } = makeInMemoryQueue([
      { request: makeRequest("bad-request"), metadata: { accountId: 7 } },
      { request: makeRequest("server-down"), metadata: { accountId: 7 } },
    ]);
    const statuses: SyncStatus[] = [];

    const controller = createMutationQueue({
      fetchRequest: async (req) => ({
        status: req.url.includes("bad-request") ? 400 : 503,
      }),
      postStatusToClients: async (s) => {
        statuses.push(s);
      },
      queue: store,
      readCurrentAccount: async () => 7,
    });

    await expect(controller.replayMutations()).rejects.toThrow("server responded 503");
    expect(items.map((entry) => entry.request.url)).toEqual([
      "https://app.example/api/v9/workspaces/1/time_entries/server-down",
    ]);
    expect(statuses.at(-1)).toEqual({ pending: 1, synced: 0, rejected: 1 });
  });
});
