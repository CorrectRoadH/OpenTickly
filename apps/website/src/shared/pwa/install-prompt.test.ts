import { describe, expect, it } from "vite-plus/test";

import { isIosDevice, resolveInstallBannerMode } from "./install-prompt.ts";

const base = { standalone: false, dismissed: false, isIos: false, canPrompt: false };

describe("resolveInstallBannerMode", () => {
  it("hides the banner inside the installed app", () => {
    expect(resolveInstallBannerMode({ ...base, standalone: true, isIos: true })).toBeNull();
    expect(resolveInstallBannerMode({ ...base, standalone: true, canPrompt: true })).toBeNull();
  });

  it("hides the banner after the user dismissed it", () => {
    expect(resolveInstallBannerMode({ ...base, dismissed: true, isIos: true })).toBeNull();
  });

  it("shows share-sheet instructions on iOS", () => {
    expect(resolveInstallBannerMode({ ...base, isIos: true })).toBe("ios-instructions");
  });

  it("shows an install button only when the browser offered a prompt", () => {
    expect(resolveInstallBannerMode(base)).toBeNull();
    expect(resolveInstallBannerMode({ ...base, canPrompt: true })).toBe("install-button");
  });
});

describe("isIosDevice", () => {
  const nav = (userAgent: string, maxTouchPoints = 0) =>
    ({ userAgent, maxTouchPoints }) as Navigator;

  it("detects iPhone and iPadOS desktop-mode Safari", () => {
    expect(isIosDevice(nav("Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X)"))).toBe(true);
    expect(isIosDevice(nav("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)", 5))).toBe(true);
  });

  it("does not treat Android or desktop Mac as iOS", () => {
    expect(isIosDevice(nav("Mozilla/5.0 (Linux; Android 15; Pixel 9)", 5))).toBe(false);
    expect(isIosDevice(nav("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)", 0))).toBe(false);
  });
});
