import { useState } from "react";
import { useTranslation } from "react-i18next";
import { formatClockDuration } from "../../features/tracking/overview-data.ts";
import {
  getTimeZoneParts,
  toTimeInputValue,
} from "../../features/tracking/time-entry-editor-utils.ts";

export function MobileDraftRounding({
  start,
  stop,
  timezone,
  onChange,
}: {
  start: Date;
  stop: Date;
  timezone: string;
  onChange: (stop: string) => void;
}) {
  const { t, i18n } = useTranslation(["mobile", "settings"]);
  const [mode, setMode] = useState<"roundDuration" | "roundStopTime" | null>(null);
  const duration = stop.getTime() - start.getTime();
  const local = getTimeZoneParts(stop, timezone);
  const clockMs = local.minutes * 60000 + stop.getUTCSeconds() * 1000 + stop.getUTCMilliseconds();
  return (
    <>
      <div className="flex flex-wrap items-center justify-end gap-x-4">
        {(["roundDuration", "roundStopTime"] as const).map((action) => (
          <button
            type="button"
            key={action}
            className="min-h-10 text-sm text-[var(--track-text-accent)] aria-pressed:underline disabled:opacity-50"
            aria-pressed={mode === action}
            disabled={duration <= 0}
            onClick={() => setMode(mode === action ? null : action)}
          >
            {t(action)}
          </button>
        ))}
      </div>
      {mode && duration > 0 ? (
        <div className="mb-2 divide-y divide-[var(--track-border)] rounded-xl bg-[var(--track-panel)] px-3">
          {[5, 15, 30].map((minutes) => {
            const step = minutes * 60000;
            // Apply the local clock delta to the instant so repeated hours retain their offset.
            const value = mode === "roundDuration" ? duration : clockMs;
            const next = new Date(stop.getTime() + (Math.round(value / step) * step - value));
            const nextLocal = getTimeZoneParts(next, timezone);
            const date =
              nextLocal.day === local.day
                ? ""
                : next.toLocaleDateString(i18n.language, {
                    timeZone: timezone,
                    month: "short",
                    day: "numeric",
                  });
            const label =
              mode === "roundDuration"
                ? formatClockDuration((next.getTime() - start.getTime()) / 1000)
                : toTimeInputValue(next, timezone);
            return (
              <button
                type="button"
                key={minutes}
                disabled={next <= start || next.getTime() === stop.getTime()}
                className="flex min-h-11 w-full items-center justify-between gap-2 text-sm tabular-nums text-[var(--track-text-accent)] disabled:text-[var(--track-text-muted)]"
                onClick={() => {
                  onChange(next.toISOString());
                  setMode(null);
                }}
              >
                <span>{t("settings:roundingMinutes", { count: minutes })}</span>
                <span>
                  {label} {date}
                </span>
              </button>
            );
          })}
        </div>
      ) : null}
    </>
  );
}
