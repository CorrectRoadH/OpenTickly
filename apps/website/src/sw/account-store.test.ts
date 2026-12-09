import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { PRIVATE_RUNTIME_CACHES } from "../shared/pwa/sw-protocol.ts";
import { readCurrentAccount, switchAccount } from "./account-store.ts";

/* Minimal in-memory CacheStorage: enough for put/match/delete by URL. */
function createFakeCaches() {
  const stores = new Map<string, Map<string, Response>>();
  const open = async (name: string) => {
    const store = stores.get(name) ?? new Map<string, Response>();
    stores.set(name, store);
    return {
      match: async (key: string) => store.get(key)?.clone(),
      put: async (key: string, response: Response) => void store.set(key, response),
      delete: async (key: string) => store.delete(key),
    };
  };
  return {
    stores,
    api: { open, delete: async (name: string) => stores.delete(name) },
  };
}

let fake: ReturnType<typeof createFakeCaches>;

beforeEach(() => {
  fake = createFakeCaches();
  vi.stubGlobal("caches", fake.api);
});

afterEach(() => {
  vi.unstubAllGlobals();
});

async function seedPrivateCaches() {
  for (const name of PRIVATE_RUNTIME_CACHES) {
    const cache = await fake.api.open(name);
    await cache.put("/api/v9/me", new Response("private"));
  }
}

function privateCachesLeft() {
  return PRIVATE_RUNTIME_CACHES.filter((name) => fake.stores.has(name));
}

describe("switchAccount", () => {
  it("drops cached private API data on sign-out", async () => {
    await switchAccount(7);
    await seedPrivateCaches();

    await switchAccount(null);

    expect(privateCachesLeft()).toEqual([]);
    expect(await readCurrentAccount()).toBeNull();
  });

  it("drops the previous account's data when a different account signs in", async () => {
    await switchAccount(7);
    await seedPrivateCaches();

    await switchAccount(8);

    expect(privateCachesLeft()).toEqual([]);
    expect(await readCurrentAccount()).toBe(8);
  });

  it("keeps cached data when the same account is announced again", async () => {
    await switchAccount(7);
    await seedPrivateCaches();

    await switchAccount(7);

    expect(privateCachesLeft()).toEqual([...PRIVATE_RUNTIME_CACHES]);
  });
});
