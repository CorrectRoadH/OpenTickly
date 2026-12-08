/* @vitest-environment jsdom */

import { afterEach, describe, expect, test } from "vite-plus/test";

import { trackVisualViewport } from "./visual-viewport.ts";

class FakeVisualViewport extends EventTarget {
  height = 800;
  offsetTop = 0;
  scale = 1;

  update(next: Partial<Pick<FakeVisualViewport, "height" | "offsetTop" | "scale">>) {
    Object.assign(this, next);
    this.dispatchEvent(new Event("resize"));
  }
}

function setup(layoutHeight = 800) {
  const vv = new FakeVisualViewport();
  const root = document.createElement("div");
  Object.defineProperty(root, "clientHeight", { configurable: true, value: layoutHeight });
  const win = { visualViewport: vv } as unknown as Window;
  const stop = trackVisualViewport(win, root);
  return { root, stop, vv };
}

function frame(root: HTMLElement) {
  return {
    height: root.style.getPropertyValue("--visual-viewport-height"),
    keyboardOpen: root.hasAttribute("data-keyboard-open"),
    top: root.style.getPropertyValue("--visual-viewport-top"),
  };
}

describe("trackVisualViewport", () => {
  let stopTracking: (() => void) | undefined;
  afterEach(() => stopTracking?.());

  test("mirrors the visible viewport into CSS variables at rest", () => {
    const { root, stop } = setup();
    stopTracking = stop;
    expect(frame(root)).toEqual({ height: "800px", keyboardOpen: false, top: "0px" });
  });

  test("shrinks the frame and flags the keyboard when the soft keyboard opens", () => {
    const { root, stop, vv } = setup();
    stopTracking = stop;

    vv.update({ height: 460, offsetTop: 120 });
    expect(frame(root)).toEqual({ height: "460px", keyboardOpen: true, top: "120px" });

    vv.dispatchEvent(new Event("scroll"));
    vv.offsetTop = 40;
    vv.dispatchEvent(new Event("scroll"));
    expect(frame(root).top).toBe("40px");

    vv.update({ height: 800, offsetTop: 0 });
    expect(frame(root)).toEqual({ height: "800px", keyboardOpen: false, top: "0px" });
  });

  test("small toolbar-driven height changes do not count as a keyboard", () => {
    const { root, stop, vv } = setup();
    stopTracking = stop;
    vv.update({ height: 740 });
    expect(frame(root)).toEqual({ height: "740px", keyboardOpen: false, top: "0px" });
  });

  test("pinch zoom falls back to the CSS layout instead of shrinking the app", () => {
    const { root, stop, vv } = setup();
    stopTracking = stop;
    vv.update({ height: 400, offsetTop: 200, scale: 2 });
    expect(frame(root)).toEqual({ height: "", keyboardOpen: false, top: "" });
  });

  test("cleanup removes listeners and clears the frame", () => {
    const { root, stop, vv } = setup();
    vv.update({ height: 460 });
    stop();
    expect(frame(root)).toEqual({ height: "", keyboardOpen: false, top: "" });
    vv.update({ height: 300 });
    expect(frame(root)).toEqual({ height: "", keyboardOpen: false, top: "" });
  });

  test("is a no-op when the browser has no visualViewport", () => {
    const root = document.createElement("div");
    const stop = trackVisualViewport({ visualViewport: null } as unknown as Window, root);
    expect(frame(root)).toEqual({ height: "", keyboardOpen: false, top: "" });
    stop();
  });
});
