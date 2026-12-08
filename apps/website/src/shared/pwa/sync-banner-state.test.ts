import { describe, expect, it } from "vite-plus/test";

import { resolveSyncBanner } from "./sync-banner-state.ts";

const online = { isOnline: true, wasOffline: false, pending: 0, lastReplay: null };

describe("resolveSyncBanner", () => {
  it("stays hidden when online with nothing queued", () => {
    expect(resolveSyncBanner(online)).toEqual({ kind: "hidden" });
  });

  it("shows the offline notice with the queued count", () => {
    expect(resolveSyncBanner({ ...online, isOnline: false, pending: 2 })).toEqual({
      kind: "offline",
      pending: 2,
    });
  });

  it("keeps showing queued writes after reconnecting until they sync", () => {
    expect(resolveSyncBanner({ ...online, wasOffline: true, pending: 1 })).toEqual({
      kind: "pending",
      pending: 1,
    });
  });

  it("confirms writes the server accepted", () => {
    expect(resolveSyncBanner({ ...online, lastReplay: { synced: 3, rejected: 0 } })).toEqual({
      kind: "synced",
      synced: 3,
    });
  });

  it("puts refused writes ahead of every other notice", () => {
    expect(
      resolveSyncBanner({ ...online, pending: 1, lastReplay: { synced: 2, rejected: 1 } }),
    ).toEqual({ kind: "rejected", rejected: 1 });
  });

  it("announces a reconnect when nothing was queued", () => {
    expect(resolveSyncBanner({ ...online, wasOffline: true })).toEqual({ kind: "reconnected" });
  });
});
