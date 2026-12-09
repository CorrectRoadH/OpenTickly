import { useEffect } from "react";

/*
 * The canonical bridge between the browser's visual viewport and layout.
 *
 * On phones the soft keyboard and browser toolbars shrink the *visual*
 * viewport without resizing the layout viewport (iOS Safari always, Android
 * Chrome by default), so `100dvh` / `inset-0` frames keep extending under the
 * keyboard and the browser pans the page to reveal the focused field —
 * pushing headers and Save buttons off screen.
 *
 * `trackVisualViewport` mirrors the visible area into CSS custom properties on
 * the root element and flags `data-keyboard-open`. Layout consumes them via
 * the `visual-viewport-frame` utility and the `keyboard-open:` variant
 * (see `app/styles.css`) — no React state, so viewport changes never
 * re-render the tree.
 */

const KEYBOARD_MIN_HEIGHT_PX = 150;
const HEIGHT_VAR = "--visual-viewport-height";
const TOP_VAR = "--visual-viewport-top";
const KEYBOARD_ATTR = "data-keyboard-open";

type ViewportSize = Pick<VisualViewport, "height" | "offsetTop" | "scale">;

function clearFrame(root: HTMLElement): void {
  root.style.removeProperty(HEIGHT_VAR);
  root.style.removeProperty(TOP_VAR);
  root.removeAttribute(KEYBOARD_ATTR);
}

function applyFrame(root: HTMLElement, viewport: ViewportSize): void {
  // While pinch-zoomed the visual viewport is a magnified window onto the
  // page; resizing the app to it would fight the zoom. Fall back to CSS.
  if (viewport.scale > 1.01) {
    clearFrame(root);
    return;
  }
  root.style.setProperty(HEIGHT_VAR, `${Math.round(viewport.height)}px`);
  root.style.setProperty(TOP_VAR, `${Math.round(viewport.offsetTop)}px`);
  const obscured = root.clientHeight - viewport.height;
  if (obscured > KEYBOARD_MIN_HEIGHT_PX) {
    root.setAttribute(KEYBOARD_ATTR, "");
  } else {
    root.removeAttribute(KEYBOARD_ATTR);
  }
}

export function trackVisualViewport(
  win: Window = window,
  root: HTMLElement = win.document.documentElement,
): () => void {
  const viewport = win.visualViewport;
  if (!viewport) return () => undefined;

  const update = () => applyFrame(root, viewport);
  update();
  viewport.addEventListener("resize", update);
  viewport.addEventListener("scroll", update);
  return () => {
    viewport.removeEventListener("resize", update);
    viewport.removeEventListener("scroll", update);
    clearFrame(root);
  };
}

/** Mount once in a full-screen mobile shell to keep frames above the keyboard. */
export function useVisualViewportFrame(): void {
  useEffect(() => trackVisualViewport(), []);
}
