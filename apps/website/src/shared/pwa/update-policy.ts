/*
 * Decides when a waiting service worker may take over this page. Switching
 * workers reloads the page, so it must never happen under work the user has
 * not saved or while a timer they are watching is running in a visible tab.
 */

export type UpdateContext = {
  /** The user pressed "Reload" in the update prompt. */
  userConfirmed: boolean;
  /** document.visibilityState === "hidden" (tab in background, app switched away). */
  documentHidden: boolean;
  /** A field has focus, a dialog is open, or a feature reported a draft. */
  hasUnsavedWork: boolean;
  /** The signed-in user has a running time entry. */
  hasRunningTimer: boolean;
};

export type UpdateAction = "apply-now" | "ask-user";

export function decideUpdateAction(context: UpdateContext): UpdateAction {
  if (context.userConfirmed) return "apply-now";
  if (context.documentHidden && !context.hasUnsavedWork && !context.hasRunningTimer) {
    return "apply-now";
  }
  return "ask-user";
}

const PRELOAD_RELOAD_WINDOW_MS = 10_000;

/**
 * A lazy chunk from the previous deploy failed to load. Reload automatically
 * at most once per window (avoids loops when the network itself is down) and
 * only when nothing unsaved would be lost.
 */
export function shouldReloadAfterChunkError(options: {
  hasUnsavedWork: boolean;
  lastReloadAt: number | null;
  now: number;
}): boolean {
  if (options.hasUnsavedWork) return false;
  if (options.lastReloadAt === null) return true;
  return options.now - options.lastReloadAt > PRELOAD_RELOAD_WINDOW_MS;
}
