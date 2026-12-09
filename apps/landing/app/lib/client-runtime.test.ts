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

  it("prevents default and reloads once per cooldown window on vite:preloadError", () => {
    const target = new EventTarget();
    const storage = new MemoryStorage();
    vi.stubGlobal("window", target);
    vi.stubGlobal("sessionStorage", storage);

    let clock = 100_000;
    const reload = vi.fn();
    const cleanupFirst = installStaleChunkRecovery({ reload, now: () => clock });

    const first = new Event("vite:preloadError", { cancelable: true });
    target.dispatchEvent(first);
    expect(first.defaultPrevented).toBe(true);
    expect(reload).toHaveBeenCalledTimes(1);

    // Duplicate event on the same page load is prevented and does not reload again.
    const second = new Event("vite:preloadError", { cancelable: true });
    target.dispatchEvent(second);
    expect(second.defaultPrevented).toBe(true);
    expect(reload).toHaveBeenCalledTimes(1);
    cleanupFirst();

    // After reload, another failure within the cooldown window is still prevented without looping.
    clock += 5_000;
    const cleanupSecond = installStaleChunkRecovery({ reload, now: () => clock });
    const third = new Event("vite:preloadError", { cancelable: true });
    target.dispatchEvent(third);
    expect(third.defaultPrevented).toBe(true);
    expect(reload).toHaveBeenCalledTimes(1);
    cleanupSecond();

    // Once the cooldown window expires, a fresh stale-chunk error triggers a reload again.
    clock += 10_000;
    const cleanupThird = installStaleChunkRecovery({ reload, now: () => clock });
    const fourth = new Event("vite:preloadError", { cancelable: true });
    target.dispatchEvent(fourth);
    expect(fourth.defaultPrevented).toBe(true);
    expect(reload).toHaveBeenCalledTimes(2);
    cleanupThird();
  });
});
