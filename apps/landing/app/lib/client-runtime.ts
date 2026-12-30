import type { MacroClientDoc } from "fumadocs-mdx/macro";

const CHUNK_RELOAD_KEY = "opentickly:landing:chunk-reload-at";
const PRELOAD_RELOAD_WINDOW_MS = 10_000;
const pendingReloads = new WeakMap<TypeError, Promise<void>>();
const documentLoads = new WeakMap<MacroClientDoc, ReturnType<MacroClientDoc["load"]>>();

/** Keep React's use() suspended on the prerendered document while its reload is in flight. */
export function loadDocument(page: MacroClientDoc) {
  if (typeof window === "undefined") return page.load();
  const cached = documentLoads.get(page);
  if (cached) return cached;

  const loading = page.load().catch(async (error: unknown) => {
    const pending = error instanceof TypeError && pendingReloads.get(error);
    if (pending) await pending;
    throw error;
  });
  documentLoads.set(page, loading);
  return loading;
}

export function isLocalHostname(hostname: string): boolean {
  const normalized = hostname.trim().toLowerCase();
  return (
    normalized === "localhost" ||
    normalized === "127.0.0.1" ||
    normalized === "[::1]" ||
    normalized === "::1" ||
    normalized.endsWith(".localhost")
  );
}

export function shouldInitLandingSentry(options: { prod: boolean; hostname: string }): boolean {
  return options.prod && !isLocalHostname(options.hostname);
}

function readLastChunkReload(): number | null {
  try {
    const value = Number(sessionStorage.getItem(CHUNK_RELOAD_KEY));
    return Number.isFinite(value) && value > 0 ? value : null;
  } catch {
    return null;
  }
}

export type StaleChunkRecoveryOptions = {
  reload?: () => void;
  now?: () => number;
};

/**
 * Reload stale chunks at most once per cooldown window. Canceling Vite's
 * preload error would resolve a failed import to undefined, which Fumadocs
 * would then try to read as an MDX module.
 */
export function installStaleChunkRecovery(options?: StaleChunkRecoveryOptions): () => void {
  if (typeof window === "undefined") return () => {};
  const reload = options?.reload ?? (() => window.location.reload());
  const now = options?.now ?? (() => Date.now());
  let reloadRequested = false;
  let finishReload: (() => void) | undefined;

  const onPreloadError = ({ payload }: VitePreloadErrorEvent) => {
    if (reloadRequested) return;

    const timestamp = now();
    const lastReloadAt = readLastChunkReload();
    if (lastReloadAt !== null && timestamp - lastReloadAt <= PRELOAD_RELOAD_WINDOW_MS) {
      return;
    }

    reloadRequested = true;
    try {
      sessionStorage.setItem(CHUNK_RELOAD_KEY, String(timestamp));
    } catch {
      // Without sessionStorage the reload guard is scoped to the current page load.
    }
    reload();
    if (payload instanceof TypeError) {
      // Vite rethrows this exact object. A blocked reload must still reach the error boundary.
      const pending = new Promise<void>((resolve) => {
        const timer = setTimeout(() => finishReload?.(), PRELOAD_RELOAD_WINDOW_MS);
        finishReload = () => {
          clearTimeout(timer);
          pendingReloads.delete(payload);
          finishReload = undefined;
          resolve();
        };
      });
      pendingReloads.set(payload, pending);
    }
  };

  window.addEventListener("vite:preloadError", onPreloadError);
  return () => {
    window.removeEventListener("vite:preloadError", onPreloadError);
    finishReload?.();
    reloadRequested = false;
  };
}
