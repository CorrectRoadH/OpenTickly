/*
 * Service worker registration and update hand-off.
 *
 * A new deploy installs a new worker that waits. This page lets it take over
 * only when decideUpdateAction allows: immediately after the user confirms in
 * the prompt, or silently while the tab is hidden with nothing unsaved and no
 * running timer. Otherwise the waiting worker activates on the next cold start.
 */
import i18n from "i18next";
import { toast } from "sonner";

import type { ClientToWorkerMessage } from "./sw-protocol.ts";
import { hasRunningTimer, hasUnsavedWork } from "./unsaved-work.ts";
import { decideUpdateAction, shouldReloadAfterChunkError } from "./update-policy.ts";

const UPDATE_TOAST_ID = "pwa-update-available";
const UPDATE_CHECK_INTERVAL_MS = 60 * 60 * 1000;
const CHUNK_RELOAD_KEY = "opentickly:chunk-reload-at";
const SKIP_WAITING_RELOAD_TIMEOUT_MS = 1_500;

export type ServiceWorkerLifecycleOptions = {
  reload?: () => void;
};

let reloadRequested = false;

function defaultReload(): void {
  window.location.reload();
}

function reloadOnce(reload: () => void): void {
  if (reloadRequested) return;
  reloadRequested = true;
  reload();
}

function currentContext(userConfirmed: boolean) {
  return {
    userConfirmed,
    documentHidden: document.visibilityState === "hidden",
    hasUnsavedWork: hasUnsavedWork(),
    hasRunningTimer: hasRunningTimer(),
  };
}

function showUpdatePrompt(apply: () => void): void {
  toast(i18n.t("toast:appUpdateAvailable"), {
    id: UPDATE_TOAST_ID,
    description: i18n.t("toast:appUpdateAvailableDescription"),
    duration: Number.POSITIVE_INFINITY,
    action: { label: i18n.t("toast:appUpdateReload"), onClick: apply },
  });
}

async function activateWaitingAndReload(reload: () => void): Promise<void> {
  if (reloadRequested) return;
  reloadRequested = true;

  if ("serviceWorker" in navigator) {
    try {
      const registration = await navigator.serviceWorker.getRegistration();
      const waiting = registration?.waiting;
      if (waiting) {
        await new Promise<void>((resolve) => {
          const timer = window.setTimeout(resolve, SKIP_WAITING_RELOAD_TIMEOUT_MS);
          navigator.serviceWorker.addEventListener(
            "controllerchange",
            () => {
              window.clearTimeout(timer);
              resolve();
            },
            { once: true },
          );
          waiting.postMessage({ type: "SKIP_WAITING" } satisfies ClientToWorkerMessage);
        });
      }
    } catch {
      // Fall through to reload even if SW inspection fails.
    }
  }

  reload();
}

export function registerServiceWorker(
  scriptUrl: string,
  scope: string,
  options?: ServiceWorkerLifecycleOptions,
): () => void {
  const reload = options?.reload ?? defaultReload;
  const container = navigator.serviceWorker;
  let registration: ServiceWorkerRegistration | null = null;
  let previousController = container.controller;
  let applyRequested = false;
  let updatePending = false;
  let trackedInstalling: ServiceWorker | null = null;

  const applyUpdate = () => {
    applyRequested = true;
    const waiting = registration?.waiting;
    if (waiting) {
      waiting.postMessage({ type: "SKIP_WAITING" } satisfies ClientToWorkerMessage);
      return;
    }
    // Another tab already activated the new worker; this page only needs to reload.
    reloadOnce(reload);
  };

  const evaluate = (userConfirmed: boolean) => {
    const action = decideUpdateAction(currentContext(userConfirmed));
    if (action === "apply-now") {
      updatePending = false;
      applyUpdate();
    } else {
      updatePending = true;
      showUpdatePrompt(() => evaluate(true));
    }
    return action;
  };

  // A worker that finished installing while a controller exists is an update
  // waiting for permission; without a controller it is the first install.
  const onInstalled = () => {
    if (!registration?.waiting || !container.controller) return;
    updatePending = true;
    evaluate(false);
  };

  const trackInstalling = (installing: ServiceWorker | null) => {
    if (!installing || installing === trackedInstalling) return;
    trackedInstalling = installing;
    installing.addEventListener("statechange", () => {
      if (installing.state === "installed") onInstalled();
    });
  };

  const onControllerChange = () => {
    const wasControlled = previousController !== null;
    previousController = container.controller;
    if (!wasControlled || reloadRequested) return; // first install or reload already triggered
    if (applyRequested) {
      updatePending = false;
      reloadOnce(reload);
      return;
    }
    // Another tab applied the update while this page still runs old code.
    // Keep updatePending = true when we must ask the user, so hiding the tab
    // later still triggers an automatic reload once safe.
    evaluate(false);
  };

  const onVisibilityChange = () => {
    if (document.visibilityState === "visible") {
      void registration?.update().catch(() => {});
      return;
    }
    if (updatePending) evaluate(false);
  };

  container.addEventListener("controllerchange", onControllerChange);
  document.addEventListener("visibilitychange", onVisibilityChange);
  const updateIntervalId = window.setInterval(
    () => void registration?.update().catch(() => {}),
    UPDATE_CHECK_INTERVAL_MS,
  );

  container
    .register(scriptUrl, { scope })
    .then((registered) => {
      registration = registered;
      if (registered.waiting) onInstalled();
      trackInstalling(registered.installing);
      registered.addEventListener("updatefound", () => {
        trackInstalling(registered.installing);
      });
    })
    // Private browsing, in-app WebViews, and browser policies reject
    // registration by design; the app then runs without offline caching.
    // Handling the rejection keeps it out of the global error reporter.
    .catch(() => {});

  return () => {
    container.removeEventListener("controllerchange", onControllerChange);
    document.removeEventListener("visibilitychange", onVisibilityChange);
    window.clearInterval(updateIntervalId);
    reloadRequested = false;
  };
}

function readLastChunkReload(): number | null {
  try {
    const value = Number(sessionStorage.getItem(CHUNK_RELOAD_KEY));
    return Number.isFinite(value) && value > 0 ? value : null;
  } catch {
    return null;
  }
}

/**
 * A tab opened before a deploy may request a lazy chunk the server no longer
 * has. Reload into the new version when safe; otherwise keep the page and ask.
 */
export function recoverFromStaleChunks(options?: ServiceWorkerLifecycleOptions): () => void {
  const reload = options?.reload ?? defaultReload;
  const onPreloadError = (event: Event) => {
    const now = Date.now();
    const shouldReload = shouldReloadAfterChunkError({
      hasUnsavedWork: hasUnsavedWork(),
      lastReloadAt: readLastChunkReload(),
      now,
    });
    if (!shouldReload) {
      showUpdatePrompt(() => {
        void activateWaitingAndReload(reload);
      });
      return;
    }
    event.preventDefault();
    try {
      sessionStorage.setItem(CHUNK_RELOAD_KEY, String(now));
    } catch {
      // Without sessionStorage the loop guard is per page load only.
    }
    void activateWaitingAndReload(reload);
  };

  window.addEventListener("vite:preloadError", onPreloadError);
  return () => {
    window.removeEventListener("vite:preloadError", onPreloadError);
    reloadRequested = false;
  };
}
