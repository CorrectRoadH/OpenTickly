/*
 * Window-side transport to the service worker. Every call is a no-op when no
 * worker is active (dev server, private browsing, unsupported browsers).
 */
import type { ClientToWorkerMessage, SyncStatus } from "./sw-protocol.ts";
import { isWorkerToClientMessage } from "./sw-protocol.ts";

async function activeWorker(): Promise<ServiceWorker | null> {
  if (typeof navigator === "undefined" || !("serviceWorker" in navigator)) return null;
  const registration = await navigator.serviceWorker.getRegistration();
  return registration?.active ?? null;
}

export async function postToWorker(message: ClientToWorkerMessage): Promise<void> {
  (await activeWorker())?.postMessage(message);
}

const WORKER_REPLY_TIMEOUT_MS = 2_000;

export async function requestSyncStatus(): Promise<SyncStatus | null> {
  const worker = await activeWorker();
  if (!worker) return null;
  const channel = new MessageChannel();
  return new Promise<SyncStatus | null>((resolve) => {
    const timer = setTimeout(() => resolve(null), WORKER_REPLY_TIMEOUT_MS);
    channel.port1.onmessage = (event: MessageEvent<unknown>) => {
      clearTimeout(timer);
      resolve(isWorkerToClientMessage(event.data) ? event.data.status : null);
    };
    worker.postMessage({ type: "GET_SYNC_STATUS" } satisfies ClientToWorkerMessage, [
      channel.port2,
    ]);
  });
}

let announcedAccountId: number | null = null;
let resyncInstalled = false;
const signOutListeners = new Set<() => void>();

/*
 * On a first visit the session usually loads before the worker is active, so
 * the announcement is repeated whenever a worker takes control of the page.
 */
function installAccountResync(): void {
  if (resyncInstalled || typeof navigator === "undefined" || !("serviceWorker" in navigator)) {
    return;
  }
  resyncInstalled = true;
  navigator.serviceWorker.addEventListener("controllerchange", () => {
    if (announcedAccountId !== null) {
      void postToWorker({ type: "SET_ACCOUNT", accountId: announcedAccountId });
    }
  });
}

/** Notifies local bridges (e.g. query-bridge) when sign-out resets the active account. */
export function onSignOutAnnounced(listener: () => void): () => void {
  signOutListeners.add(listener);
  return () => signOutListeners.delete(listener);
}

/** Tells the worker which account is signed in; a change drops cached private data. */
export function announceAccount(accountId: number): void {
  announcedAccountId = accountId;
  installAccountResync();
  void postToWorker({ type: "SET_ACCOUNT", accountId });
}

/**
 * Drops cached private API data and waits for the worker's ack (with a short
 * timeout fallback) so private caches are cleared before logout finishes.
 */
export async function announceSignOut(): Promise<void> {
  announcedAccountId = null;
  for (const listener of signOutListeners) listener();
  const worker = await activeWorker();
  if (!worker) return;
  if (typeof MessageChannel === "undefined") {
    worker.postMessage({ type: "SIGN_OUT" } satisfies ClientToWorkerMessage);
    return;
  }
  const channel = new MessageChannel();
  await new Promise<void>((resolve) => {
    const timer = setTimeout(resolve, WORKER_REPLY_TIMEOUT_MS);
    channel.port1.onmessage = () => {
      clearTimeout(timer);
      resolve();
    };
    worker.postMessage({ type: "SIGN_OUT" } satisfies ClientToWorkerMessage, [channel.port2]);
  });
}

export function requestMutationReplay(): void {
  void postToWorker({ type: "REPLAY_MUTATIONS" });
}
