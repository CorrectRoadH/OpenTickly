import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { announceAccount, announceSignOut, onSignOutAnnounced } from "./sw-client.ts";

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe("announceSignOut", () => {
  it("waits for the worker's MessageChannel ack before resolving", async () => {
    let ackPort: MessagePort | undefined;
    const postMessage = vi.fn((_msg: unknown, transfer?: Transferable[]) => {
      ackPort = transfer?.[0] as MessagePort | undefined;
    });
    vi.stubGlobal("navigator", {
      serviceWorker: { getRegistration: async () => ({ active: { postMessage } }) },
    });

    let settled = false;
    const signOutPromise = announceSignOut().then(() => {
      settled = true;
    });

    await vi.waitFor(() => expect(postMessage).toHaveBeenCalledTimes(1));
    expect(postMessage).toHaveBeenCalledWith({ type: "SIGN_OUT" }, [expect.anything()]);
    expect(settled).toBe(false);

    ackPort!.postMessage({ type: "SIGN_OUT_ACK" });
    await signOutPromise;
    expect(settled).toBe(true);
  });

  it("falls back cleanly via timeout if the worker never acks", async () => {
    vi.useFakeTimers();
    const postMessage = vi.fn();
    vi.stubGlobal("navigator", {
      serviceWorker: { getRegistration: async () => ({ active: { postMessage } }) },
    });

    let settled = false;
    const signOutPromise = announceSignOut().then(() => {
      settled = true;
    });

    await vi.advanceTimersByTimeAsync(1_999);
    expect(settled).toBe(false);
    await vi.advanceTimersByTimeAsync(1);
    await signOutPromise;
    expect(settled).toBe(true);
  });

  it("notifies sign-out listeners and is a no-op without a service worker", async () => {
    const listener = vi.fn();
    const unsubscribe = onSignOutAnnounced(listener);
    vi.stubGlobal("navigator", {
      serviceWorker: { getRegistration: async () => undefined },
    });

    await expect(announceSignOut()).resolves.toBeUndefined();
    expect(listener).toHaveBeenCalledTimes(1);
    unsubscribe();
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
