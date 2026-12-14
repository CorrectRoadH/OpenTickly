/* @vitest-environment jsdom */
import { render, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vite-plus/test";

import { TimerHeaderControls } from "./TimerHeaderControls.tsx";
import { SummaryStat } from "./overview-views.tsx";

afterEach(() => {
  vi.unstubAllGlobals();
});

it("keeps French list totals compact at 1165px until the full row fits", async () => {
  let resize!: () => void;
  vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) => {
    callback(0);
    return 1;
  });
  vi.stubGlobal("cancelAnimationFrame", vi.fn());
  vi.stubGlobal(
    "ResizeObserver",
    class {
      constructor(callback: () => void) {
        resize = callback;
      }
      observe() {}
      disconnect() {}
    },
  );

  const header = (week: string) => (
    <TimerHeaderControls>
      <SummaryStat label="Total du jour" value="0:00:00" />
      <SummaryStat label={week} value="0:00:00 h" />
    </TimerHeaderControls>
  );
  const french = header("Total de la semaine");
  const { container, rerender } = render(french);
  const row = container.firstElementChild!;
  let viewport = 1165;
  const sidebarAndPadding = 260;
  const compact = () => row.hasAttribute("data-compact");
  Object.defineProperties(row, {
    clientWidth: { get: () => viewport - sidebarAndPadding },
    scrollWidth: {
      get: () => {
        const required = compact() ? 1101 : row.textContent?.includes("semaine") ? 1205 : 1150;
        return Math.max(viewport, required) - sidebarAndPadding;
      },
    },
  });

  resize();
  expect(compact()).toBe(true);
  // The row getting shorter triggers another ResizeObserver delivery.
  resize();
  expect(compact()).toBe(true);
  viewport = 1204;
  resize();
  expect(compact()).toBe(true);
  viewport = 1205;
  resize();
  expect(compact()).toBe(false);
  viewport = 1165;
  resize();
  expect(compact()).toBe(true);
  rerender(header("Week total"));
  await waitFor(() => expect(compact()).toBe(false));
});
