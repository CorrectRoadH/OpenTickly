/*
 * Persists which account the worker currently serves. The worker can be
 * stopped at any time, so the value lives in Cache Storage, not in memory.
 */
import { PRIVATE_RUNTIME_CACHES } from "../shared/pwa/sw-protocol.ts";

const META_CACHE = "opentickly-pwa-meta";
const ACCOUNT_KEY = "/__opentickly/account";

export async function readCurrentAccount(): Promise<number | null> {
  const cache = await caches.open(META_CACHE);
  const response = await cache.match(ACCOUNT_KEY);
  if (!response) return null;
  const value: unknown = await response.json();
  return typeof value === "number" ? value : null;
}

async function writeCurrentAccount(accountId: number | null): Promise<void> {
  const cache = await caches.open(META_CACHE);
  if (accountId === null) {
    await cache.delete(ACCOUNT_KEY);
    return;
  }
  await cache.put(
    ACCOUNT_KEY,
    new Response(JSON.stringify(accountId), { headers: { "Content-Type": "application/json" } }),
  );
}

export async function clearPrivateRuntimeCaches(): Promise<void> {
  await Promise.all(PRIVATE_RUNTIME_CACHES.map((name) => caches.delete(name)));
}

/**
 * Records the signed-in account. Switching to a different account drops every
 * cached private API response so the new account starts from network data.
 */
export async function switchAccount(accountId: number | null): Promise<void> {
  const previous = await readCurrentAccount();
  if (previous === accountId) return;
  // Includes null -> account: caches written before ownership was recorded
  // (older worker versions) have no known owner.
  await clearPrivateRuntimeCaches();
  await writeCurrentAccount(accountId);
}
