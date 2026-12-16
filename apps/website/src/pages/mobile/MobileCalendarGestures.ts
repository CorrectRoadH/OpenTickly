import { useEffect, useRef, useState, type PointerEvent } from "react";
import type { GithubComTogglTogglApiInternalModelsTimeEntry as Entry } from "../../shared/api/generated/public-track/types.gen.ts";
import { shiftEntry } from "./MobileCalendarDay.ts";

type Press = { id: number; x: number; y: number; timer?: number };
const snap = (minutes: number) => Math.round(minutes / 15) * 15;

export function useCalendarGestures(
  minutes: number,
  create: (minute: number) => void,
  edit: (entry: Entry, original?: Entry) => void,
) {
  const press = useRef<Press | null>(null);
  const suppressClick = useRef(false);
  const [preview, setPreview] = useState<{ entry: Entry; delta: number } | null>(null);
  useEffect(() => () => window.clearTimeout(press.current?.timer), [minutes]);
  function reset() {
    window.clearTimeout(press.current?.timer);
    press.current = null;
    setPreview(null);
  }
  function begin(event: PointerEvent) {
    reset();
    suppressClick.current = false;
    if (event.button !== 0 || event.isPrimary === false) return;
    const current = { id: event.pointerId, x: event.clientX, y: event.clientY };
    press.current = current;
    event.currentTarget.setPointerCapture?.(event.pointerId);
    return current;
  }
  function slot(minute: number) {
    const at = (y: number, element: HTMLElement) =>
      Math.max(0, Math.min(minutes - 30, snap(minute + y - element.getBoundingClientRect().top)));
    return {
      onPointerDown(event: PointerEvent<HTMLButtonElement>) {
        const current = begin(event);
        if (!current) return;
        const value = at(event.clientY, event.currentTarget);
        press.current = {
          ...current,
          timer: window.setTimeout(() => {
            suppressClick.current = true;
            reset();
            create(value);
          }, 500),
        };
      },
      onPointerMove(event: PointerEvent) {
        const current = press.current;
        if (
          current &&
          current.id === event.pointerId &&
          Math.hypot(event.clientX - current.x, event.clientY - current.y) > 8
        ) {
          suppressClick.current = true;
          reset();
        }
      },
      onPointerUp: reset,
      onPointerCancel: reset,
      onLostPointerCapture: reset,
      onClick(event: React.MouseEvent<HTMLButtonElement>) {
        if (!event.detail) create(minute);
        else if (!suppressClick.current) create(at(event.clientY, event.currentTarget));
      },
    };
  }
  function block(entry: Entry) {
    return {
      onPointerDown(event: PointerEvent) {
        if (entry.stop) begin(event);
        else suppressClick.current = false;
      },
      onPointerMove(event: PointerEvent) {
        const current = press.current;
        if (!current || current.id !== event.pointerId) return;
        const delta = snap(event.clientY - current.y);
        if (delta) suppressClick.current = true;
        setPreview(delta ? { entry, delta } : null);
      },
      onPointerUp(event: PointerEvent) {
        const current = press.current;
        if (!current || current.id !== event.pointerId) return;
        const delta = snap(event.clientY - current.y);
        reset();
        if (!delta) return;
        suppressClick.current = true;
        const moved = shiftEntry(entry, delta);
        if (moved) edit(moved, entry);
      },
      onPointerCancel: reset,
      onLostPointerCapture: reset,
      onClick(event: React.MouseEvent) {
        if (!event.detail || !suppressClick.current) edit(entry);
      },
      onKeyDown(event: React.KeyboardEvent) {
        if (!entry.stop || !["ArrowUp", "ArrowDown"].includes(event.key)) return;
        event.preventDefault();
        const moved = shiftEntry(entry, event.key === "ArrowUp" ? -15 : 15);
        if (moved) edit(moved, entry);
      },
    };
  }
  return { slot, block, preview };
}
