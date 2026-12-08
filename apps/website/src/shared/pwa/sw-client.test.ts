import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { announceAccount, announceSignOut } from "./sw-client.ts";

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("announceSignOut", () => {
  it("asks the active worker to drop private caches", async () => {
    const postMessage = vi.fn();
    vi.stubGlobal("navigator", {
      serviceWorker: { getRegistration: async () => ({ active: { postMessage } }) },
    });

    await announceSignOut();

    expect(postMessage).toHaveBeenCalledWith({ type: "SIGN_OUT" });
  });

  it("is a no-op without a service worker", async () => {
    vi.stubGlobal("navigator", {
      serviceWorker: { getRegistration: async () => undefined },
    });

    await expect(announceSignOut()).resolves.toBeUndefined();
  });
});

describe("announceAccount", () => {
  it("repeats the account when a worker takes control after the session loaded", async () => {
    const postMessage = vi.fn();
    const listeners: Array<() => void> = [];
    let active: { postMessage: typeof postMessage } | null = null;
    vi.stubGlobal("navigator", {
      serviceWorker: {
        addEventListener: (_type: string, listener: () => void) => listeners.push(listener),
        getRegistration: async () => (active ? { active } : undefined),
      },
    });

    announceAccount(7);
    await Promise.resolve();
    expect(postMessage).not.toHaveBeenCalled();

    active = { postMessage };
    for (const listener of listeners) listener();
    await vi.waitFor(() =>
      expect(postMessage).toHaveBeenCalledWith({ type: "SET_ACCOUNT", accountId: 7 }),
    );
  });
});
