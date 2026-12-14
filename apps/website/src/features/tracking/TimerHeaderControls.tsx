import { type ReactNode, useLayoutEffect, useRef } from "react";

export function TimerHeaderControls({ children }: { children: ReactNode }) {
  const ref = useRef<HTMLDivElement>(null);

  useLayoutEffect(() => {
    const row = ref.current;
    if (!row || typeof ResizeObserver === "undefined") return;

    const measure = () => {
      // Measure the full row before paint, even after a height-only resize in compact mode.
      row.removeAttribute("data-compact");
      row.toggleAttribute("data-compact", row.scrollWidth > row.clientWidth);
    };

    measure();
    let frame = 0;
    const resize = new ResizeObserver(() => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(measure);
    });
    resize.observe(row);
    const content = new MutationObserver(measure);
    content.observe(row, { characterData: true, childList: true, subtree: true });
    return () => {
      cancelAnimationFrame(frame);
      resize.disconnect();
      content.disconnect();
    };
  }, []);

  return (
    <div className="group/timer-controls flex items-center gap-4" ref={ref}>
      {children}
    </div>
  );
}
