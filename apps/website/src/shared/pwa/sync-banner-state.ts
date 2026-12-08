/*
 * Which connectivity / offline-sync message the mobile shell shows. Pure so
 * every combination is unit tested; OfflineBanner only renders the result.
 */

export type SyncBannerState =
  | { kind: "hidden" }
  | { kind: "offline"; pending: number }
  | { kind: "pending"; pending: number }
  | { kind: "rejected"; rejected: number }
  | { kind: "synced"; synced: number }
  | { kind: "reconnected" };

export type LastReplay = { synced: number; rejected: number } | null;

export function resolveSyncBanner(input: {
  isOnline: boolean;
  wasOffline: boolean;
  pending: number;
  lastReplay: LastReplay;
}): SyncBannerState {
  if (!input.isOnline) return { kind: "offline", pending: input.pending };
  // A refused write needs the user's attention more than a success notice.
  if (input.lastReplay && input.lastReplay.rejected > 0) {
    return { kind: "rejected", rejected: input.lastReplay.rejected };
  }
  if (input.pending > 0) return { kind: "pending", pending: input.pending };
  if (input.lastReplay && input.lastReplay.synced > 0) {
    return { kind: "synced", synced: input.lastReplay.synced };
  }
  if (input.wasOffline) return { kind: "reconnected" };
  return { kind: "hidden" };
}
