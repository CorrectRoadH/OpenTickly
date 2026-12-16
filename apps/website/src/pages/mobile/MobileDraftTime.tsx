import { useState } from "react";
import { useTranslation } from "react-i18next";
import { CirclePlay, CircleStop } from "lucide-react";
import { MobileDurationDial } from "./MobileDurationDial.tsx";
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
      <MobileDurationDial
        start={start}
        stop={details.stop ? stop : undefined}
        timezone={timezone}
        seconds={seconds}
        format={durationFormat}
        adjust={adjust}
        changeStart={(value) => change({ ...details, start: value })}
      />
    </>
  );
}
