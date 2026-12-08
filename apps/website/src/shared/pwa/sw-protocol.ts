/*
 * Message contract between window clients and the service worker (src/sw.ts).
 * Both sides import these definitions so the wire format has one source.
 */

export const MUTATION_QUEUE_NAME = "offline-mutations";

/*
 * Runtime caches that hold account-private API responses. They are deleted
 * when the signed-in account changes or signs out so a second account on the
 * same device never sees the first account's data, even offline.
 */
export const PRIVATE_RUNTIME_CACHES = [
  "api-user",
  "api-session",
  "api-time-entries",
  "api-workspace",
  "api-organization",
  "api-reports",
  "api-goals",
  // Legacy cache from the NetworkFirst mutation strategy; never holds data now.
  "api-mutations",
] as const;

export type PrivateRuntimeCache = (typeof PRIVATE_RUNTIME_CACHES)[number];

export type SyncStatus = {
  /** Queued writes owned by the current account that have not reached the server. */
  pending: number;
  /** Writes the server confirmed during the last replay. */
  synced: number;
  /** Writes the server refused (4xx other than 401/408/429) and were dropped. */
  rejected: number;
};

export type ClientToWorkerMessage =
  | { type: "SKIP_WAITING" }
  | { type: "SET_ACCOUNT"; accountId: number }
  | { type: "SIGN_OUT" }
  | { type: "GET_SYNC_STATUS" }
  | { type: "REPLAY_MUTATIONS" };

export type WorkerToClientMessage = { type: "SYNC_STATUS"; status: SyncStatus };

export function isWorkerToClientMessage(value: unknown): value is WorkerToClientMessage {
  return (
    typeof value === "object" &&
    value !== null &&
    (value as { type?: unknown }).type === "SYNC_STATUS" &&
    typeof (value as { status?: unknown }).status === "object"
  );
}
