/**
 * Post-login return path handling.
 *
 * `/login?redirect=<path>` lets a page that needs a session (e.g. the OAuth
 * consent page) send the user through the normal login flow and come back.
 * Only same-site relative paths are accepted so the parameter can never be
 * turned into an open redirect.
 *
 * SSO logins leave the SPA for the identity provider and the backend always
 * lands them on `/`, so the return path is kept in sessionStorage for that
 * hop; the home route reads it and then clears it.
 */

const pendingReturnPathKey = "opentickly:pending-return-path";
const pendingReturnPathTtlMs = 10 * 60 * 1000;

export function sanitizeReturnPath(raw: unknown): string | undefined {
  if (typeof raw !== "string") return undefined;
  const value = raw.trim();
  // Must be an absolute path on this site: "/x", never "//host" or "/\host".
  if (!value.startsWith("/") || value.startsWith("//") || value.includes("\\")) {
    return undefined;
  }
  // Reject control characters, which browsers strip and could turn into "//".
  if (hasControlCharacter(value)) return undefined;

  const base = "https://return-path.invalid";
  let parsed: URL;
  try {
    parsed = new URL(value, base);
  } catch {
    return undefined;
  }
  if (parsed.origin !== base) return undefined;

  const path = `${parsed.pathname}${parsed.search}${parsed.hash}`;
  // Returning to the login page itself would loop.
  if (parsed.pathname === "/login" || parsed.pathname.startsWith("/login/")) {
    return undefined;
  }
  return path;
}

function hasControlCharacter(value: string): boolean {
  for (let index = 0; index < value.length; index += 1) {
    const code = value.charCodeAt(index);
    if (code < 0x20 || code === 0x7f) return true;
  }
  return false;
}

type PendingReturnPath = { path: string; savedAt: number };

export function rememberPendingReturnPath(raw: unknown, now = Date.now()): void {
  const path = sanitizeReturnPath(raw);
  if (!path) return;
  const record: PendingReturnPath = { path, savedAt: now };
  try {
    window.sessionStorage.setItem(pendingReturnPathKey, JSON.stringify(record));
  } catch {
    // Storage disabled: the user lands on the home page after SSO instead.
  }
}

// Pure read so it is safe in render (StrictMode may call it twice); the
// caller clears the record once it has committed to the navigation.
export function readPendingReturnPath(now = Date.now()): string | undefined {
  let stored: string | null;
  try {
    stored = window.sessionStorage.getItem(pendingReturnPathKey);
  } catch {
    return undefined;
  }
  if (!stored) return undefined;
  try {
    const record = JSON.parse(stored) as Partial<PendingReturnPath>;
    if (typeof record.savedAt !== "number" || now - record.savedAt > pendingReturnPathTtlMs) {
      return undefined;
    }
    return sanitizeReturnPath(record.path);
  } catch {
    return undefined;
  }
}

export function clearPendingReturnPath(): void {
  try {
    window.sessionStorage.removeItem(pendingReturnPathKey);
  } catch {
    // Storage disabled: nothing was stored.
  }
}

export function buildLoginRedirectSearch(path: string | undefined): { redirect?: string } {
  const redirect = sanitizeReturnPath(path);
  return redirect ? { redirect } : {};
}
