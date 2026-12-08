import { describe, expect, it } from "vite-plus/test";

import { decideUpdateAction, shouldReloadAfterChunkError } from "./update-policy.ts";

const idleHidden = {
  userConfirmed: false,
  documentHidden: true,
  hasUnsavedWork: false,
  hasRunningTimer: false,
};

describe("decideUpdateAction", () => {
  it("applies silently only in a hidden tab with nothing to lose", () => {
    expect(decideUpdateAction(idleHidden)).toBe("apply-now");
  });

  it("asks instead of reloading a visible tab", () => {
    expect(decideUpdateAction({ ...idleHidden, documentHidden: false })).toBe("ask-user");
  });

  it("does not reload under an unsaved draft, even in the background", () => {
    expect(decideUpdateAction({ ...idleHidden, hasUnsavedWork: true })).toBe("ask-user");
  });

  it("does not reload while a timer is running, even in the background", () => {
    expect(decideUpdateAction({ ...idleHidden, hasRunningTimer: true })).toBe("ask-user");
  });

  it("applies when the user confirms, whatever else is open", () => {
    expect(
      decideUpdateAction({
        userConfirmed: true,
        documentHidden: false,
        hasUnsavedWork: true,
        hasRunningTimer: true,
      }),
    ).toBe("apply-now");
  });
});

describe("shouldReloadAfterChunkError", () => {
  it("reloads into the new deploy when nothing is unsaved", () => {
    expect(shouldReloadAfterChunkError({ hasUnsavedWork: false, lastReloadAt: null, now: 1 })).toBe(
      true,
    );
  });

  it("keeps the page when a draft would be lost", () => {
    expect(shouldReloadAfterChunkError({ hasUnsavedWork: true, lastReloadAt: null, now: 1 })).toBe(
      false,
    );
  });

  it("does not loop when the chunk still fails right after a reload", () => {
    expect(
      shouldReloadAfterChunkError({ hasUnsavedWork: false, lastReloadAt: 1_000, now: 5_000 }),
    ).toBe(false);
    expect(
      shouldReloadAfterChunkError({ hasUnsavedWork: false, lastReloadAt: 1_000, now: 20_000 }),
    ).toBe(true);
  });
});
