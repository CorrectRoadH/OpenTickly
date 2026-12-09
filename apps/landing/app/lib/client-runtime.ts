const CHUNK_RELOAD_KEY = "opentickly:landing:chunk-reload-at";
const PRELOAD_RELOAD_WINDOW_MS = 10_000;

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
 * A tab opened before a landing site deploy may request a lazy chunk that no
 * longer exists on the server. Prevent Vite's unhandled preload error from
 * escaping to Sentry and reload at most once per cooldown window.
 */
export function installStaleChunkRecovery(options?: StaleChunkRecoveryOptions): () => void {
  if (typeof window === "undefined") return () => {};
  const reload = options?.reload ?? (() => window.location.reload());
  const now = options?.now ?? (() => Date.now());
  let reloadRequested = false;

  const onPreloadError = (event: Event) => {
    event.preventDefault();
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
  };

  window.addEventListener("vite:preloadError", onPreloadError);
  return () => {
    window.removeEventListener("vite:preloadError", onPreloadError);
    reloadRequested = false;
  };
}
