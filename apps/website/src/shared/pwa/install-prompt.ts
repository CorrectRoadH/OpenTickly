/*
 * Install affordance state. `beforeinstallprompt` fires early, often before
 * any React tree mounts, so it is captured at startup (main.tsx) and exposed
 * through an external store.
 */
import { useSyncExternalStore } from "react";

export type BeforeInstallPromptEvent = Event & {
  prompt(): Promise<void>;
  userChoice: Promise<{ outcome: "accepted" | "dismissed" }>;
};

export type InstallBannerMode = "ios-instructions" | "install-button" | null;

export function resolveInstallBannerMode(input: {
  standalone: boolean;
  dismissed: boolean;
  isIos: boolean;
  canPrompt: boolean;
}): InstallBannerMode {
  if (input.standalone || input.dismissed) return null;
  // iOS has no install prompt API; users add the app from the share sheet.
  if (input.isIos) return "ios-instructions";
  return input.canPrompt ? "install-button" : null;
}

export function isStandaloneDisplay(): boolean {
  return (
    window.matchMedia("(display-mode: standalone)").matches ||
    window.matchMedia("(display-mode: fullscreen)").matches ||
    (navigator as Navigator & { standalone?: boolean }).standalone === true
  );
}

export function isIosDevice(nav: Navigator = navigator): boolean {
  // iPadOS 13+ reports a desktop Mac user agent but has touch points.
  return (
    /iPad|iPhone|iPod/.test(nav.userAgent) ||
    (nav.userAgent.includes("Macintosh") && nav.maxTouchPoints > 1)
  );
}

let deferredPrompt: BeforeInstallPromptEvent | null = null;
let installed = false;
const listeners = new Set<() => void>();

function notify(): void {
  for (const listener of listeners) listener();
}

export function captureInstallPrompt(): void {
  window.addEventListener("beforeinstallprompt", (event) => {
    event.preventDefault();
    deferredPrompt = event as BeforeInstallPromptEvent;
    notify();
  });
  window.addEventListener("appinstalled", () => {
    deferredPrompt = null;
    installed = true;
    notify();
  });
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

export function useInstallPromptAvailable(): boolean {
  return useSyncExternalStore(
    subscribe,
    () => deferredPrompt !== null && !installed,
    () => false,
  );
}

export async function promptInstall(): Promise<void> {
  const prompt = deferredPrompt;
  if (!prompt) return;
  // A prompt event can be used once; the browser fires a new one if allowed.
  deferredPrompt = null;
  notify();
  await prompt.prompt();
  await prompt.userChoice;
}
