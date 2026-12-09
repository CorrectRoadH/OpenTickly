export type ResolvedTheme = "dark" | "light";
export type ThemePreference = ResolvedTheme | "system";

export const THEME_STORAGE_KEY = "opentickly:theme";

// Matches --track-canvas in packages/web-ui/src/tokens.css and the manifest.
const themeColors: Record<ResolvedTheme, string> = {
  dark: "#1b1b1b",
  light: "#f7f7f8",
};

export function getStoredThemePreference(): ThemePreference {
  try {
    const value = window.localStorage.getItem(THEME_STORAGE_KEY);
    return isThemePreference(value) ? value : "system";
  } catch {
    return "system";
  }
}

export function setStoredThemePreference(preference: ThemePreference): void {
  try {
    window.localStorage.setItem(THEME_STORAGE_KEY, preference);
  } catch {
    // Theme selection still works for this page when storage is unavailable.
  }
}

export function resolveTheme(preference: ThemePreference): ResolvedTheme {
  if (preference !== "system") return preference;
  return window.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
}

export function applyThemePreference(preference: ThemePreference): ResolvedTheme {
  const resolvedTheme = resolveTheme(preference);
  document.documentElement.dataset.theme = resolvedTheme;
  document.documentElement.style.colorScheme = resolvedTheme;
  syncThemeColorMeta(preference, resolvedTheme);
  return resolvedTheme;
}

/*
 * index.html ships one theme-color per prefers-color-scheme so the browser UI
 * matches before any script runs. A "system" preference keeps that per-scheme
 * pairing; an explicit preference paints every variant with the chosen theme so
 * the browser chrome follows the in-app switch whatever the OS scheme is.
 */
function syncThemeColorMeta(preference: ThemePreference, resolvedTheme: ResolvedTheme): void {
  const metas = Array.from(
    document.head.querySelectorAll<HTMLMetaElement>('meta[name="theme-color"]'),
  );
  if (metas.length === 0) {
    const meta = document.createElement("meta");
    meta.name = "theme-color";
    document.head.append(meta);
    metas.push(meta);
  }

  for (const meta of metas) {
    const schemeTheme =
      preference === "system" ? themeForMedia(meta.getAttribute("media") ?? "") : null;
    meta.content = themeColors[schemeTheme ?? resolvedTheme];
  }
}

function themeForMedia(media: string): ResolvedTheme | null {
  if (media.includes("prefers-color-scheme: dark")) return "dark";
  if (media.includes("prefers-color-scheme: light")) return "light";
  return null;
}

function isThemePreference(value: string | null): value is ThemePreference {
  return value === "system" || value === "light" || value === "dark";
}
