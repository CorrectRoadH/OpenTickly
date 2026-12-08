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

let updatePending = false;
let reloadRequested = false;

function reloadOnce(): void {
  if (reloadRequested) return;
  reloadRequested = true;
  window.location.reload();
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

export function registerServiceWorker(scriptUrl: string, scope: string): void {
  const container = navigator.serviceWorker;
  let registration: ServiceWorkerRegistration | null = null;
  let previousController = container.controller;
  let applyRequested = false;

  const applyUpdate = () => {
    applyRequested = true;
    const waiting = registration?.waiting;
    if (waiting) {
      waiting.postMessage({ type: "SKIP_WAITING" } satisfies ClientToWorkerMessage);
      return;
    }
    // Another tab already activated the new worker; this page only needs to reload.
    reloadOnce();
  };

  const evaluate = (userConfirmed: boolean) => {
    if (decideUpdateAction(currentContext(userConfirmed)) === "apply-now") {
      applyUpdate();
    } else {
      showUpdatePrompt(() => evaluate(true));
    }
  };

  // A worker that finished installing while a controller exists is an update
  // waiting for permission; without a controller it is the first install.
  const onInstalled = () => {
    if (!registration?.waiting || !container.controller) return;
    updatePending = true;
    evaluate(false);
  };

  container.addEventListener("controllerchange", () => {
    const wasControlled = previousController !== null;
    previousController = container.controller;
    if (!wasControlled) return; // first install claimed this page
    updatePending = false;
    if (applyRequested) {
      reloadOnce();
      return;
    }
    // Another tab applied the update while this page still runs old code.
    evaluate(false);
  });

  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible") {
      void registration?.update().catch(() => {});
      return;
    }
    if (updatePending) evaluate(false);
  });
  window.setInterval(() => void registration?.update().catch(() => {}), UPDATE_CHECK_INTERVAL_MS);

  container
    .register(scriptUrl, { scope })
    .then((registered) => {
      registration = registered;
      if (registered.waiting) onInstalled();
      registered.addEventListener("updatefound", () => {
        const installing = registered.installing;
        installing?.addEventListener("statechange", () => {
          if (installing.state === "installed") onInstalled();
        });
      });
    })
    // Private browsing, in-app WebViews, and browser policies reject
    // registration by design; the app then runs without offline caching.
    // Handling the rejection keeps it out of the global error reporter.
    .catch(() => {});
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
export function recoverFromStaleChunks(): void {
  window.addEventListener("vite:preloadError", (event) => {
    const now = Date.now();
    const reload = shouldReloadAfterChunkError({
      hasUnsavedWork: hasUnsavedWork(),
      lastReloadAt: readLastChunkReload(),
      now,
    });
    if (!reload) {
      showUpdatePrompt(reloadOnce);
      return;
    }
    event.preventDefault();
    try {
      sessionStorage.setItem(CHUNK_RELOAD_KEY, String(now));
    } catch {
      // Without sessionStorage the loop guard is per page load only.
    }
    reloadOnce();
  });
}
