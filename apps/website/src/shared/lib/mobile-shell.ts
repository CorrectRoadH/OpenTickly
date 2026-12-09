type ViewportProbe = {
  innerHeight: number;
  innerWidth: number;
  matchMedia: (query: string) => { matches: boolean };
};

const MOBILE_MAX_WIDTH = 768;
// Phones in landscape are wider than the breakpoint but far shorter than any
// tablet (iPad mini landscape is 744px tall), so a short touch-only screen is
// still a phone and keeps the mobile shell.
const PHONE_LANDSCAPE_MAX_HEIGHT = 600;

/** The single rule for choosing the `/m/*` mobile shell over the desktop shell. */
export function prefersMobileShell(win: ViewportProbe | undefined = globalThis.window): boolean {
  if (!win) return false;
  if (win.innerWidth < MOBILE_MAX_WIDTH) return true;
  return (
    win.innerHeight < PHONE_LANDSCAPE_MAX_HEIGHT && win.matchMedia("(pointer: coarse)").matches
  );
}
