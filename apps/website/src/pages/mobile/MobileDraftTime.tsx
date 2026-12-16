import { type PointerEvent, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { CirclePlay, CircleStop } from "lucide-react";
import { DurationInput } from "../../features/tracking/DurationInput.tsx";
import {
  applyTimeInputValue,
  buildDateInTimeZone,
  getTimeZoneParts,
  toTimeInputValue,
} from "../../features/tracking/time-entry-editor-utils.ts";
import { useUserPreferences } from "../../shared/query/useUserPreferences.ts";
import { MobileDraftRounding } from "./MobileDraftRounding.tsx";
import { MobileTimePicker } from "./MobileTimePicker.tsx";
import type { DraftDetails } from "./MobileTimerDraft.tsx";

function two(value: number) {
  return String(value).padStart(2, "0");
}

export function MobileDraftTime({
  details,
  lastStop,
  change,
  timezone,
  duration,
  invalid,
}: {
  details: DraftDetails;
  lastStop?: string;
  change: (value: DraftDetails) => void;
  timezone: string;
  duration: number;
  invalid: boolean;
}) {
  const { t, i18n } = useTranslation(["mobile", "tracking"]);
  const { durationFormat } = useUserPreferences();
  const [picker, setPicker] = useState<"start" | "stop" | null>(null);
  const start = new Date(details.start ?? Date.now());
  const stop = new Date(details.stop ?? Date.now());
  const current = picker === "stop" ? stop : start;
  const parts = getTimeZoneParts(current, timezone);
  function adjust(seconds: number) {
    if (details.stop)
      change({ ...details, stop: new Date(start.getTime() + seconds * 1000).toISOString() });
    else
      change({
        ...details,
        start: seconds ? new Date(Date.now() - seconds * 1000).toISOString() : undefined,
      });
  }
  const seconds = Math.max(0, duration);
  const fraction = seconds === 0 ? 0 : (((seconds - 1) % 3600) + 1) / 3600;
  const angle = fraction * 2 * Math.PI;
  const drag = useRef({ minute: 0, hours: 0 });
  function turn(event: PointerEvent<SVGCircleElement>, initial: boolean) {
    const circle = event.currentTarget;
    if (!event.isPrimary || circle.closest("fieldset")?.disabled) return;
    if (initial) circle.setPointerCapture(event.pointerId);
    else if (!circle.hasPointerCapture(event.pointerId)) return;
    const rect = circle.getBoundingClientRect();
    const radians = Math.atan2(
      event.clientX - rect.left - rect.width / 2,
      rect.top + rect.height / 2 - event.clientY,
    );
    const minute = Math.round(((radians < 0 ? radians + Math.PI * 2 : radians) * 30) / Math.PI);
    const state = drag.current;
    if (initial) state.hours = Math.max(0, Math.ceil(seconds / 3600) - 1);
    else if (state.minute - minute > 30) state.hours++;
    else if (minute - state.minute > 30) state.hours = Math.max(0, state.hours - 1);
    state.minute = initial && minute === 0 ? 60 : minute;
    adjust((state.hours * 60 + state.minute) * 60);
  }
  const timeClass = "min-h-10 rounded-md bg-[var(--track-surface)] px-2 text-base tabular-nums";
  return (
    <>
      {picker ? (
        <MobileTimePicker
          title={picker === "start" ? t("editStartTime") : t("editEndTime")}
          testId="mobile-time-picker"
          hour={parts.hours}
          minute={parts.minutes}
          onClose={() => setPicker(null)}
          onChange={(hour, minute) => {
            const next = applyTimeInputValue(current, two(hour) + ":" + two(minute), timezone);
            if (next) change({ ...details, [picker]: next.toISOString() });
          }}
        />
      ) : null}
      <div className="mt-2 flex justify-end">
        <button
          type="button"
          className="min-h-10 text-right text-sm text-[var(--track-text-accent)] disabled:text-[var(--track-text-muted)]"
          disabled={!lastStop || Date.parse(lastStop) >= stop.getTime()}
          onClick={() => change({ ...details, start: lastStop })}
        >
          {t("lastStopTime")}
          {lastStop
            ? " · " +
              new Date(lastStop).toLocaleString(i18n.language, {
                timeZone: timezone,
                month: "short",
                day: "numeric",
                hour: "2-digit",
                minute: "2-digit",
                hourCycle: "h23",
              })
            : ""}
        </button>
      </div>
      <div className="divide-y divide-[var(--track-border)] rounded-xl bg-[var(--track-panel)] px-3">
        {(["start", "stop"] as const).map((field) => {
          const first = field === "start";
          const date = first ? start : stop;
          const local = getTimeZoneParts(date, timezone);
          const Icon = first ? CirclePlay : CircleStop;
          return (
            <div key={field} className="flex min-h-12 items-center gap-1.5">
              <Icon className="size-4 shrink-0" />
              <span className="mr-auto text-sm">{first ? t("start") : t("end")}</span>
              {!first && !details.stop ? (
                <span className="px-2 text-base tabular-nums text-[var(--track-text-muted)]">
                  --:--
                </span>
              ) : (
                <>
                  <button
                    type="button"
                    className={timeClass}
                    aria-label={first ? t("editStartTime") : t("editEndTime")}
                    data-testid={first ? "mobile-start-time-trigger" : "mobile-end-time-trigger"}
                    onClick={() => setPicker(field)}
                  >
                    {toTimeInputValue(date, timezone)}
                  </button>
                  <input
                    type="date"
                    className={timeClass + " min-w-0 w-[46%] max-w-40"}
                    value={[local.year, two(local.month), two(local.day)].join("-")}
                    aria-label={first ? t("tracking:pickStartDate") : t("tracking:pickStopDate")}
                    onChange={(event) => {
                      if (!event.target.value) return;
                      const [year, month, day] = event.target.value.split("-").map(Number);
                      change({
                        ...details,
                        [field]: buildDateInTimeZone(
                          { ...local, year, month, day },
                          timezone,
                        ).toISOString(),
                      });
                    }}
                  />
                </>
              )}
            </div>
          );
        })}
      </div>
      {details.stop ? (
        <MobileDraftRounding
          start={start}
          stop={stop}
          timezone={timezone}
          onChange={(value) => change({ ...details, stop: value })}
        />
      ) : null}
      {invalid ? (
        <p role="alert" className="mt-1 text-sm text-[var(--track-danger-text)]">
          {t("endBeforeStart")}
        </p>
      ) : null}
      <div className="relative mx-auto mt-2 grid aspect-square w-full max-w-60 place-items-center">
        <svg
          aria-hidden="true"
          data-testid="duration-dial"
          viewBox="0 0 240 240"
          className="pointer-events-none absolute inset-0 size-full fill-none"
        >
          <circle cx="120" cy="120" r="106" stroke="var(--track-border)" strokeWidth="16" />
          <circle
            cx="120"
            cy="120"
            r="106"
            stroke="var(--track-accent)"
            strokeWidth="16"
            pathLength="1"
            strokeDasharray={fraction + " 1"}
            transform="rotate(-90 120 120)"
          />
          {Array.from({ length: 60 }, (_, i) => (
            <path
              key={i}
              d={i % 5 === 0 ? "M120 26v7" : "M120 26v3"}
              transform={"rotate(" + i * 6 + " 120 120)"}
              stroke="var(--track-text-muted)"
              opacity={i % 5 === 0 ? 1 : 0.45}
            />
          ))}
          <circle
            cx={120 + 106 * Math.sin(angle)}
            cy={120 - 106 * Math.cos(angle)}
            r="9"
            fill="var(--track-accent)"
            stroke="var(--track-surface)"
            strokeWidth="3"
          />
          {[60, 15, 30, 45].map((label, i) => (
            <text
              key={label}
              x={120 + 78 * Math.sin((i * Math.PI) / 2)}
              y={124 - 78 * Math.cos((i * Math.PI) / 2)}
              fontSize="10"
              textAnchor="middle"
              fill="var(--track-text-muted)"
            >
              {label}
            </text>
          ))}
          <circle
            cx="120"
            cy="120"
            r="106"
            stroke="transparent"
            strokeWidth="38"
            className="pointer-events-auto touch-none cursor-pointer"
            onPointerDown={(event) => turn(event, true)}
            onPointerMove={(event) => turn(event, false)}
          />
        </svg>
        <div className="flex flex-col items-center">
          <span className="text-xs font-semibold uppercase tracking-wider text-[var(--track-text-muted)]">
            {t("duration")}
          </span>
          <DurationInput
            ariaLabel={t("tracking:editDuration")}
            className="h-11 w-32 rounded-lg bg-transparent text-center text-xl! font-bold! tabular-nums"
            format={durationFormat}
            onCommit={adjust}
            seconds={seconds}
            testId="mobile-duration-input"
          />
          <div className="flex gap-3">
            {[-5, 5].map((step) => (
              <button
                key={step}
                type="button"
                className="min-h-11 min-w-11 rounded-full text-sm font-semibold text-[var(--track-text-accent)] disabled:opacity-40"
                disabled={step < 0 && seconds <= (details.stop ? 300 : 0)}
                onClick={() => adjust(Math.max(0, seconds + step * 60))}
              >
                {step > 0 ? "+5" : "−5"}
              </button>
            ))}
          </div>
        </div>
      </div>
    </>
  );
}
