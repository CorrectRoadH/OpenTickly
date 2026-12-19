/*
 * Pure request classification used by the service worker. Kept free of
 * Workbox and worker globals so it can be unit tested in jsdom.
 */

// Server-owned path prefixes (mirrors the dev proxy in vite.config.ts). A
// navigation to any of these must reach the server and keep its own status.
const SERVER_PATH_PREFIXES = [
  "/api/",
  "/auth/",
  "/web/v1/",
  "/reports/api/",
  "/insights/api/",
  "/import/v1/",
  "/admin/v1/",
  "/webhooks/api/",
  "/files/",
] as const;

const SERVER_EXACT_PATHS = new Set(["/healthz", "/readyz"]);

// MCP OAuth endpoints (docs/mcp/oauth.md). `/oauth/consent` is an app route,
// so only the exact server paths match, as in the dev proxy.
const SERVER_PATH_PATTERNS = [
  /^\/oauth\/(?:authorize|token|register|revoke)(?:\/|$)/,
  /^\/\.well-known\/oauth-(?:authorization-server|protected-resource)(?:\/|$)/,
  /^\/mcp(?:\/|$)/,
] as const;

/**
 * True when a navigation should be answered with the precached app shell.
 * Server endpoints and anything that looks like a file (has an extension in
 * its last segment) keep their real network response, including 404s.
 */
export function isAppNavigationPath(pathname: string): boolean {
  if (SERVER_EXACT_PATHS.has(pathname)) return false;
  if (SERVER_PATH_PREFIXES.some((prefix) => pathname.startsWith(prefix))) return false;
  if (SERVER_PATH_PATTERNS.some((pattern) => pattern.test(pathname))) return false;
  const lastSegment = pathname.slice(pathname.lastIndexOf("/") + 1);
  return !lastSegment.includes(".");
}

const QUEUEABLE_MUTATION_PATH = /^\/api\/v9\/workspaces\/\d+\/time_entries(\/|$)/;
const MUTATION_METHODS = new Set(["POST", "PUT", "PATCH", "DELETE"]);

/**
 * Only time-entry writes are queued for offline replay. Session, auth and
 * account endpoints must never be replayed later (a queued logout or login
 * would fire under whoever is signed in at replay time).
 */
export function isQueueableMutation(method: string, pathname: string): boolean {
  return MUTATION_METHODS.has(method.toUpperCase()) && QUEUEABLE_MUTATION_PATH.test(pathname);
}

export type ReplayOutcome = "synced" | "retry-later" | "auth-required" | "rejected";

/**
 * Maps a replayed request's HTTP status to what the queue should do with it.
 * fetch() resolves for HTTP errors, so the status must be inspected explicitly.
 */
export function classifyReplayResponse(status: number): ReplayOutcome {
  if (status >= 200 && status < 400) return "synced";
  if (status === 401) return "auth-required";
  if (status === 408 || status === 429 || status >= 500) return "retry-later";
  return "rejected";
}

export type QueueOwnership = "replay" | "keep" | "drop";

/**
 * A queued write is replayed only for the account that created it. Entries
 * without an owner are dropped rather than replayed under an arbitrary account.
 */
export function resolveQueueOwnership(
  ownerAccountId: number | undefined,
  currentAccountId: number | null,
): QueueOwnership {
  if (ownerAccountId === undefined) return "drop";
  if (currentAccountId === null) return "keep";
  return ownerAccountId === currentAccountId ? "replay" : "keep";
}
