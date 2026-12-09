import { describe, expect, it } from "vite-plus/test";

import { prefersMobileShell } from "./mobile-shell.ts";

function viewport(width: number, height: number, coarse: boolean) {
  return {
    innerHeight: height,
    innerWidth: width,
    matchMedia: (query: string) => ({ matches: query === "(pointer: coarse)" && coarse }),
  };
}

describe("prefersMobileShell", () => {
  it("uses the mobile shell below the 768px breakpoint", () => {
    expect(prefersMobileShell(viewport(390, 844, true))).toBe(true);
    expect(prefersMobileShell(viewport(700, 900, false))).toBe(true);
  });

  it("keeps a phone turned to landscape in the mobile shell", () => {
    expect(prefersMobileShell(viewport(844, 390, true))).toBe(true);
    expect(prefersMobileShell(viewport(932, 430, true))).toBe(true);
  });

  it("gives tablets and desktop windows the desktop shell", () => {
    expect(prefersMobileShell(viewport(1133, 744, true))).toBe(false); // iPad mini landscape
    expect(prefersMobileShell(viewport(768, 1024, true))).toBe(false); // iPad portrait
    expect(prefersMobileShell(viewport(1280, 500, false))).toBe(false); // short mouse window
  });
});
