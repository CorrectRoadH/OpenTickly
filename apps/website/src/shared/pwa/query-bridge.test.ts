import { QueryClient } from "@tanstack/react-query";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { connectQueryClientToPwa } from "./query-bridge.ts";
import { hasRunningTimer, setRunningTimerProbe } from "./unsaved-work.ts";

const signOutListeners = vi.hoisted(() => new Set<() => void>());
const announceAccount = vi.hoisted(() => vi.fn());
const announceSignOut = vi.hoisted(() =>
  vi.fn(async () => {
    for (const listener of signOutListeners) listener();
  }),
);
const onSignOutAnnounced = vi.hoisted(() =>
  vi.fn((listener: () => void) => {
    signOutListeners.add(listener);
    return () => signOutListeners.delete(listener);
  }),
);

vi.mock("./sw-client.ts", () => ({
  announceAccount,
  announceSignOut,
  onSignOutAnnounced,
  requestMutationReplay: vi.fn(),
  requestSyncStatus: vi.fn(async () => null),
}));

afterEach(() => {
  announceAccount.mockReset();
  announceSignOut.mockClear();
  signOutListeners.clear();
  setRunningTimerProbe(() => false);
});

describe("connectQueryClientToPwa", () => {
  it("announces each newly signed-in account to the worker once", () => {
    const client = new QueryClient();
    connectQueryClientToPwa(client);

    client.setQueryData(["web-session"], { user: { id: 7 } });
    client.setQueryData(["web-session"], { user: { id: 7 }, extra: true });
    client.setQueryData(["web-session"], { user: { id: 8 } });

    expect(announceAccount.mock.calls).toEqual([[7], [8]]);
  });

  it("re-announces User A after logout via queryClient.clear() and re-login", () => {
    const client = new QueryClient();
    connectQueryClientToPwa(client);

    client.setQueryData(["web-session"], { user: { id: 7 } });
    // Simulates session removal without prior announceSignOut()
    client.clear();
    client.setQueryData(["web-session"], { user: { id: 7 } });

    expect(announceSignOut).toHaveBeenCalledTimes(1);
    expect(announceAccount.mock.calls).toEqual([[7], [7]]);
  });

  it("re-announces User A after explicit announceSignOut() followed by queryClient.clear()", async () => {
    const client = new QueryClient();
    connectQueryClientToPwa(client);

    client.setQueryData(["web-session"], { user: { id: 7 } });
    await announceSignOut();
    client.clear();
    client.setQueryData(["web-session"], { user: { id: 7 } });

    // No duplicate sign-out message when announceSignOut() already ran before clear()
    expect(announceSignOut).toHaveBeenCalledTimes(1);
    expect(announceAccount.mock.calls).toEqual([[7], [7]]);
  });

  it("resets and signs out when session data transitions to null", () => {
    const client = new QueryClient();
    connectQueryClientToPwa(client);

    client.setQueryData(["web-session"], { user: { id: 7 } });
    client.setQueryData(["web-session"], null);
    client.setQueryData(["web-session"], { user: { id: 7 } });

    expect(announceSignOut).toHaveBeenCalledTimes(1);
    expect(announceAccount.mock.calls).toEqual([[7], [7]]);
  });

  it("reports a running timer from the current-entry query", () => {
    const client = new QueryClient();
    connectQueryClientToPwa(client);

    client.setQueryData(["current-time-entry"], null);
    expect(hasRunningTimer()).toBe(false);

    client.setQueryData(["current-time-entry"], { id: 1, duration: -1 });
    expect(hasRunningTimer()).toBe(true);
  });
});
