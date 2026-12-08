import { QueryClient } from "@tanstack/react-query";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { connectQueryClientToPwa } from "./query-bridge.ts";
import { hasRunningTimer, setRunningTimerProbe } from "./unsaved-work.ts";

const announceAccount = vi.hoisted(() => vi.fn());
vi.mock("./sw-client.ts", () => ({
  announceAccount,
  requestMutationReplay: vi.fn(),
  requestSyncStatus: vi.fn(async () => null),
}));

afterEach(() => {
  announceAccount.mockReset();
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

  it("reports a running timer from the current-entry query", () => {
    const client = new QueryClient();
    connectQueryClientToPwa(client);

    client.setQueryData(["current-time-entry"], null);
    expect(hasRunningTimer()).toBe(false);

    client.setQueryData(["current-time-entry"], { id: 1, duration: -1 });
    expect(hasRunningTimer()).toBe(true);
  });
});
