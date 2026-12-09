/// <reference lib="webworker" />
// @ts-nocheck — compiled by vite-plugin-pwa via Rollup, not tsc
import {
  cleanupOutdatedCaches,
  createHandlerBoundToURL,
  precacheAndRoute,
} from "workbox-precaching";
import { clientsClaim } from "workbox-core";
import { registerRoute } from "workbox-routing";
import { NetworkFirst, NetworkOnly } from "workbox-strategies";
import { ExpirationPlugin } from "workbox-expiration";

import type { ClientToWorkerMessage } from "./shared/pwa/sw-protocol.ts";
import { switchAccount } from "./sw/account-store.ts";
import { createWorkboxMutationQueue } from "./sw/mutation-queue.ts";
import { isAppNavigationPath, isQueueableMutation } from "./sw/routing.ts";

declare let self: ServiceWorkerGlobalScope;

// A new worker waits until a page sends SKIP_WAITING (see
// shared/pwa/register-service-worker.ts) so an open tab with an unsaved draft
// is never switched to new code underneath it. The first install has no
// previous worker, so claiming clients right away is safe.
clientsClaim();

// Precache static assets (injected by vite-plugin-pwa). Hashed assets are
// immutable; index.html is revisioned, so a new deploy yields a new worker.
cleanupOutdatedCaches();
precacheAndRoute(self.__WB_MANIFEST);

// App-shell fallback for application routes only: server endpoints and
// unknown files keep their real network responses (including 404s).
const appShellHandler = createHandlerBoundToURL("index.html");
registerRoute(
  ({ request, url }) =>
    request.mode === "navigate" &&
    url.origin === self.location.origin &&
    isAppNavigationPath(url.pathname),
  appShellHandler,
);

// ─── Runtime caching: GET API responses (network first, offline fallback) ───

const NETWORK_TIMEOUT_SECONDS = 4;

const longExpiration = () => new ExpirationPlugin({ maxEntries: 100, maxAgeSeconds: 24 * 60 * 60 });
const shortExpiration = () => new ExpirationPlugin({ maxEntries: 50, maxAgeSeconds: 5 * 60 });

function cacheApi(match: (pathname: string) => boolean, cacheName: string, short = false): void {
  registerRoute(
    ({ url }) => url.origin === self.location.origin && match(url.pathname),
    new NetworkFirst({
      cacheName,
      networkTimeoutSeconds: NETWORK_TIMEOUT_SECONDS,
      plugins: [short ? shortExpiration() : longExpiration()],
    }),
  );
}

cacheApi((p) => p === "/api/v9/me" || p === "/api/v9/me/preferences", "api-user");
cacheApi((p) => p === "/web/v1/session", "api-session");
cacheApi((p) => p.startsWith("/api/v9/me/time_entries"), "api-time-entries", true);
cacheApi(
  (p) => /^\/api\/v9\/workspaces\/\d+\/(projects|tags|clients|tasks|favorites)/.test(p),
  "api-workspace",
);
cacheApi((p) => /^\/api\/v9\/organizations\/\d+/.test(p), "api-organization");
cacheApi(
  (p) => p.startsWith("/reports/api/v3/") && p.includes("/weekly/time_entries"),
  "api-reports",
  true,
);
cacheApi((p) => /^\/api\/v9\/workspaces\/\d+\/goals/.test(p), "api-goals");

// ─── Offline writes: time-entry mutations are queued when the network fails ───

const mutationQueue = createWorkboxMutationQueue();
const mutationStrategy = new NetworkOnly({ plugins: [mutationQueue.plugin] });
for (const method of ["POST", "PUT", "PATCH", "DELETE"] as const) {
  registerRoute(
    ({ url, request }) =>
      url.origin === self.location.origin && isQueueableMutation(request.method, url.pathname),
    mutationStrategy,
    method,
  );
}

// ─── Page ↔ worker messages ───

async function handleMessage(message: ClientToWorkerMessage, port?: MessagePort): Promise<void> {
  switch (message.type) {
    case "SKIP_WAITING":
      await self.skipWaiting();
      return;
    case "SET_ACCOUNT":
      await switchAccount(message.accountId);
      await mutationQueue.replayMutations().catch(() => {});
      return;
    case "SIGN_OUT":
      try {
        await switchAccount(null);
        await mutationQueue.broadcastSyncStatus({ synced: 0, rejected: 0 });
      } finally {
        port?.postMessage({ type: "SIGN_OUT_ACK" });
      }
      return;
    case "GET_SYNC_STATUS":
      port?.postMessage({
        type: "SYNC_STATUS",
        status: {
          pending: await mutationQueue.countPendingForCurrentAccount(),
          synced: 0,
          rejected: 0,
        },
      });
      return;
    case "REPLAY_MUTATIONS":
      await mutationQueue.replayMutations().catch(() => {});
      return;
  }
}

self.addEventListener("message", (event: ExtendableMessageEvent) => {
  const message = event.data as ClientToWorkerMessage | undefined;
  if (!message || typeof message.type !== "string") return;
  event.waitUntil(handleMessage(message, event.ports[0]));
});
