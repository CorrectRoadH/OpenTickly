import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import {
  applyThemePreference,
  getStoredThemePreference,
  setStoredThemePreference,
  THEME_STORAGE_KEY,
} from "./theme-runtime.ts";

afterEach(() => {
  document.documentElement.removeAttribute("data-theme");
  document.documentElement.style.colorScheme = "";
  for (const meta of document.head.querySelectorAll('meta[name="theme-color"]')) meta.remove();
  localStorage.clear();
  vi.unstubAllGlobals();
});

describe("theme runtime", () => {
  it("uses the operating-system theme when no preference is stored", () => {
    vi.stubGlobal("matchMedia", createMatchMedia(true));

    expect(applyThemePreference("system")).toBe("dark");
    expect(document.documentElement).toHaveAttribute("data-theme", "dark");
    expect(document.documentElement.style.colorScheme).toBe("dark");
  });

  it("applies an explicit light preference independently of the operating system", () => {
    vi.stubGlobal("matchMedia", createMatchMedia(true));
    document.head.insertAdjacentHTML("beforeend", '<meta name="theme-color" content="#000000">');

    expect(applyThemePreference("light")).toBe("light");
    expect(document.documentElement).toHaveAttribute("data-theme", "light");
    expect(document.head.querySelector('meta[name="theme-color"]')).toHaveAttribute(
      "content",
      "#f7f7f8",
    );
  });

  it("keeps the per-scheme theme-color pair for the system preference", () => {
    vi.stubGlobal("matchMedia", createMatchMedia(false));
    insertSchemeThemeColors();

    applyThemePreference("system");

    expect(themeColorContents()).toEqual(["#f7f7f8", "#1b1b1b"]);
  });

  it("paints both scheme variants with an explicit in-app theme", () => {
    vi.stubGlobal("matchMedia", createMatchMedia(false));
    insertSchemeThemeColors();

    applyThemePreference("dark");
    expect(themeColorContents()).toEqual(["#1b1b1b", "#1b1b1b"]);

    applyThemePreference("light");
    expect(themeColorContents()).toEqual(["#f7f7f8", "#f7f7f8"]);
  });

  it("persists only supported preferences", () => {
    localStorage.setItem(THEME_STORAGE_KEY, "sepia");
    expect(getStoredThemePreference()).toBe("system");

    setStoredThemePreference("dark");
    expect(getStoredThemePreference()).toBe("dark");
  });
});

function insertSchemeThemeColors(): void {
  document.head.insertAdjacentHTML(
    "beforeend",
    '<meta name="theme-color" media="(prefers-color-scheme: light)" content="#f7f7f8">' +
      '<meta name="theme-color" media="(prefers-color-scheme: dark)" content="#1b1b1b">',
  );
}

function themeColorContents(): string[] {
  return Array.from(
    document.head.querySelectorAll<HTMLMetaElement>('meta[name="theme-color"]'),
    (meta) => meta.content,
  );
}

function createMatchMedia(matches: boolean): typeof window.matchMedia {
  return vi.fn().mockReturnValue({
    addEventListener: vi.fn(),
    matches,
    media: "(prefers-color-scheme: dark)",
    onchange: null,
    removeEventListener: vi.fn(),
  });
}
