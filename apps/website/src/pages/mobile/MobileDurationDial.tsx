import { useRef, type PointerEvent } from "react";
import { useTranslation } from "react-i18next";
import { Play, Square } from "lucide-react";
import { DurationInput } from "../../features/tracking/DurationInput.tsx";
import type { DurationFormat } from "../../features/tracking/overview-data.ts";
import {
  getTimeZoneParts,
  toTimeInputValue,
} from "../../features/tracking/time-entry-editor-utils.ts";

function point(minute: number, radius: number) {
  const angle = (minute * Math.PI) / 30;
  return { x: 120 + radius * Math.sin(angle), y: 120 - radius * Math.cos(angle) };
}
function position(e: PointerEvent, element: Element) {
  const rect = element.getBoundingClientRect();
  return (
    (Math.atan2(e.clientX - rect.left - rect.width / 2, rect.top + rect.height / 2 - e.clientY) *
      30) /
    Math.PI
  );
}

export function MobileDurationDial({
  start,
  stop,
  timezone,
  seconds,
  format,
  adjust,
  changeStart,
}: {
  start: Date;
  stop?: Date;
  timezone: string;
  seconds: number;
  format: DurationFormat;
  adjust: (seconds: number) => void;
  changeStart: (value: string) => void;
}) {
  const { t } = useTranslation(["mobile", "tracking"]);
  const fraction = seconds === 0 ? 0 : (((seconds - 1) % 3600) + 1) / 3600;
  const first = stop ? getTimeZoneParts(start, timezone).minutes + start.getSeconds() / 60 : 0;
  const last = first + fraction * 60;
  const thumb = point(last, 102);
  const dial = useRef<HTMLDivElement>(null);
  const gesture = useRef({ minute: 0, delta: 0, duration: 0 });
  const drag = useRef({ minute: 0, hours: 0 });
  function turn(event: PointerEvent<SVGCircleElement>, initial: boolean) {
    const circle = event.currentTarget;
    if (!event.isPrimary || circle.closest("fieldset")?.disabled) return;
    if (initial) circle.setPointerCapture(event.pointerId);
    else if (!circle.hasPointerCapture(event.pointerId)) return;
    const minute = Math.round((position(event, circle) + 60) % 60);
    const state = drag.current;
    if (initial) state.hours = Math.max(0, Math.ceil(seconds / 3600) - 1);
    else if (state.minute - minute > 30) state.hours++;
    else if (minute - state.minute > 30) state.hours = Math.max(0, state.hours - 1);
    state.minute = initial && minute === 0 ? 60 : minute;
    adjust((state.hours * 60 + state.minute) * 60);
  }

  function handle(edge: "start" | "stop", value: Date, minute: number) {
    const isStart = edge === "start";
    // Spread close handles around their midpoint, including across the hour boundary.
    const gap = ((last - first + 90) % 60) - 30;
    const shift = Math.abs(gap) < 5 ? ((gap < 0 ? -1 : 1) * (5 - Math.abs(gap))) / 2 : 0;
    const center = point(minute + (isStart ? -shift : shift), 102);
    function update(duration: number) {
      if (duration <= 0 || !stop) return;
      if (isStart) changeStart(new Date(stop.getTime() - duration * 1000).toISOString());
      else adjust(duration);
    }
    return (
      <button
        key={edge}
        type="button"
        data-testid={"dial-" + edge}
        aria-label={
          (isStart ? t("editStartTime") : t("editEndTime")) +
          " " +
          toTimeInputValue(value, timezone)
        }
        className="absolute grid size-11 -translate-x-1/2 -translate-y-1/2 touch-none cursor-grab place-items-center rounded-full active:cursor-grabbing"
        style={{ left: center.x / 2.4 + "%", top: center.y / 2.4 + "%" }}
        onKeyDown={(e) => {
          const step = ["ArrowUp", "ArrowRight"].includes(e.key)
            ? 1
            : ["ArrowDown", "ArrowLeft"].includes(e.key)
              ? -1
              : 0;
          if (!step) return;
          e.preventDefault();
          update(seconds + (isStart ? -1 : 1) * step * 60);
        }}
        onPointerDown={(e) => {
          if (!e.isPrimary || e.button !== 0 || !dial.current) return;
          e.currentTarget.setPointerCapture(e.pointerId);
          gesture.current = { minute: position(e, dial.current), delta: 0, duration: seconds };
        }}
        onPointerMove={(e) => {
          if (!e.currentTarget.hasPointerCapture(e.pointerId) || !dial.current) return;
          const next = position(e, dial.current),
            g = gesture.current;
          g.delta += ((next - g.minute + 90) % 60) - 30;
          g.minute = next;
          update(g.duration + (isStart ? -1 : 1) * Math.round(g.delta) * 60);
        }}
        onPointerCancel={() => update(gesture.current.duration)}
        onClick={(e) => {
          if (e.detail === 0) update(seconds + (isStart ? -60 : 60));
        }}
      >
        <span className="grid size-7 place-items-center rounded-full border-2 border-neutral-950 bg-white text-neutral-950 shadow-sm">
          {isStart ? (
            <Play size={11} fill="currentColor" />
          ) : (
            <Square size={10} fill="currentColor" />
          )}
        </span>
      </button>
    );
  }
  return (
    <>
      <div
        ref={dial}
        className="relative mx-auto mt-2 grid aspect-square w-full max-w-72 place-items-center"
      >
        <svg
          aria-hidden="true"
          data-testid="duration-dial"
          viewBox="0 0 240 240"
          className="pointer-events-none absolute inset-0 size-full fill-none"
        >
          <circle cx="120" cy="120" r="102" stroke="var(--track-border)" strokeWidth="24" />
          <circle
            cx="120"
            cy="120"
            r="102"
            stroke="var(--track-accent)"
            strokeWidth="24"
            pathLength="1"
            strokeDasharray={fraction + " 1"}
            transform={"rotate(" + (first * 6 - 90) + " 120 120)"}
          />
          {Array.from({ length: 60 }, (_, i) => (
            <path
              key={i}
              d={i % 5 === 0 ? "M120 31v6" : "M120 31v3"}
              transform={"rotate(" + i * 6 + " 120 120)"}
              stroke="var(--track-text-muted)"
              opacity={i % 5 === 0 ? 1 : 0.45}
            />
          ))}
          {Array.from({ length: 12 }, (_, i) => {
            const { x, y } = point(i * 5, 74);
            return (
              <text
                className="pointer-events-auto cursor-pointer"
                onClick={() =>
                  !dial.current?.closest("fieldset")?.disabled &&
                  adjust((Math.max(0, Math.ceil(seconds / 3600) - 1) * 60 + (i * 5 || 60)) * 60)
                }
                key={i}
                x={x}
                y={y + 3.5}
                fontSize="11"
                textAnchor="middle"
                fill={i % 3 === 0 ? "var(--track-text-accent)" : "currentColor"}
              >
                {i * 5 || 60}
              </text>
            );
          })}
          {!stop ? (
            <circle
              cx={thumb.x}
              cy={thumb.y}
              r="10"
              fill="var(--track-accent)"
              stroke="var(--track-surface)"
              strokeWidth="3"
            />
          ) : null}
          <circle
            cx="120"
            cy="120"
            r="102"
            stroke="transparent"
            strokeWidth="36"
            className="pointer-events-auto touch-none cursor-pointer"
            onPointerDown={(e) => turn(e, true)}
            onPointerMove={(e) => turn(e, false)}
          />
        </svg>
        <div className="flex flex-col items-center">
          <span className="text-[10px] font-semibold uppercase tracking-wider text-[var(--track-text-muted)]">
            {t("duration")}
          </span>
          <DurationInput
            ariaLabel={t("tracking:editDuration")}
            className="h-11 w-28 rounded-lg bg-transparent text-center text-xl! font-bold! tabular-nums"
            format={format}
            onCommit={adjust}
            seconds={seconds}
            testId="mobile-duration-input"
          />
          {stop ? (
            <span className="text-xs tabular-nums text-[var(--track-text-muted)]">
              {toTimeInputValue(start, timezone)} – {toTimeInputValue(stop, timezone)}
            </span>
          ) : null}
        </div>
        {stop ? (
          <>
            {handle("start", start, first)}
            {handle("stop", stop, last)}
          </>
        ) : null}
      </div>
      <div className="flex justify-between px-9">
        {[-5, 5].map((step) => (
          <button
            key={step}
            type="button"
            className="min-h-11 min-w-11 rounded-full text-sm font-semibold text-[var(--track-text-accent)] disabled:opacity-40"
            disabled={step < 0 && seconds <= (stop ? 300 : 0)}
            onClick={() => adjust(Math.max(0, seconds + step * 60))}
          >
            {step > 0 ? "+5" : "−5"}
          </button>
        ))}
      </div>
    </>
  );
}
