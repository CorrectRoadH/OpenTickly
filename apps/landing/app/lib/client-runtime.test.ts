import { browser } from "fumadocs-mdx/runtime/browser";
import type { InternalTypeConfig } from "fumadocs-mdx/runtime/types";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";
import {
  installStaleChunkRecovery,
  isLocalHostname,
  shouldInitLandingSentry,
} from "./client-runtime.ts";

class MemoryStorage {
  #values = new Map<string, string>();
  getItem(key: string) {
    return this.#values.get(key) ?? null;
  }
  setItem(key: string, value: string) {
    this.#values.set(key, value);
  }
  clear() {
    this.#values.clear();
  }
}

describe("landing Sentry host guard", () => {
  it("disables Sentry on localhost and loopback addresses", () => {
    for (const hostname of ["localhost", "127.0.0.1", "[::1]", "::1", "preview.localhost"]) {
      expect(isLocalHostname(hostname)).toBe(true);
      expect(shouldInitLandingSentry({ prod: true, hostname })).toBe(false);
    }
  });

  it("enables Sentry on production hostnames only when built for prod", () => {
    expect(shouldInitLandingSentry({ prod: true, hostname: "opentickly.com" })).toBe(true);
    expect(shouldInitLandingSentry({ prod: false, hostname: "opentickly.com" })).toBe(false);
  });
});

describe("installStaleChunkRecovery", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("preserves the original MDX import error through the Fumadocs loader during reload", async () => {
    const target = new EventTarget();
    vi.stubGlobal("window", target);
    vi.stubGlobal("sessionStorage", new MemoryStorage());
    const reload = vi.fn();
    const cleanup = installStaleChunkRecovery({ reload });
    const failure = new TypeError("Failed to fetch dynamically imported module");
    const collections = browser<typeof import("../../source.config"), InternalTypeConfig>();
    const docs = collections.doc("docs", {
      "./en/index.mdx": async () => {
        // Like Vite's import helper, a canceled preload error resolves to undefined.
        const event = new Event("vite:preloadError", { cancelable: true });
        target.dispatchEvent(Object.assign(event, { payload: failure }));
        if (!event.defaultPrevented) throw failure;
      },
    });
    const loader = docs.createClientLoader({ component: () => null });

    await expect(loader.preload("en/index.mdx")).rejects.toBe(failure);
    expect(reload).toHaveBeenCalledTimes(1);
    cleanup();
  });

  it("reloads once per cooldown window without canceling vite:preloadError", () => {
    const target = new EventTarget();
    const storage = new MemoryStorage();
    vi.stubGlobal("window", target);
    vi.stubGlobal("sessionStorage", storage);

    let clock = 100_000;
    const reload = vi.fn();
    const cleanupFirst = installStaleChunkRecovery({ reload, now: () => clock });

    const first = new Event("vite:preloadError", { cancelable: true });
    target.dispatchEvent(first);
    expect(first.defaultPrevented).toBe(false);
    expect(reload).toHaveBeenCalledTimes(1);

    // A duplicate event on the same page does not reload again.
    const second = new Event("vite:preloadError", { cancelable: true });
    target.dispatchEvent(second);
    expect(second.defaultPrevented).toBe(false);
    expect(reload).toHaveBeenCalledTimes(1);
    cleanupFirst();

    // After reload, another failure within the cooldown window must not loop.
    clock += 5_000;
    const cleanupSecond = installStaleChunkRecovery({ reload, now: () => clock });
    const third = new Event("vite:preloadError", { cancelable: true });
    target.dispatchEvent(third);
    expect(third.defaultPrevented).toBe(false);
    expect(reload).toHaveBeenCalledTimes(1);
    cleanupSecond();

    // Once the cooldown window expires, a fresh stale-chunk error triggers a reload again.
    clock += 10_000;
    const cleanupThird = installStaleChunkRecovery({ reload, now: () => clock });
    const fourth = new Event("vite:preloadError", { cancelable: true });
    target.dispatchEvent(fourth);
    expect(fourth.defaultPrevented).toBe(false);
    expect(reload).toHaveBeenCalledTimes(2);
    cleanupThird();
  });
});
