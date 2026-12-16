import { type ReactElement, useState } from "react";
import { useTranslation } from "react-i18next";

import { DurationInput } from "../../features/tracking/DurationInput.tsx";
import { type DurationFormat, formatClockDuration } from "../../features/tracking/overview-data.ts";
import {
  applyTimeInputValue,
  getTimeZoneParts,
  toTimeInputValue,
} from "../../features/tracking/time-entry-editor-utils.ts";
import { MobileTimePicker } from "./MobileTimePicker.tsx";

type MobileTimeEntryTimeSectionProps = {
  durationFormat: DurationFormat;
  durationSeconds: number;
  invalidRange: boolean;
  isRunning: boolean;
  onStartIsoChange: (iso: string) => void;
  onStopIsoChange: (iso: string) => void;
  startIso: string;
  stopIso: string;
  timezone: string;
};

export function MobileTimeEntryTimeSection({
  durationFormat,
  durationSeconds,
  invalidRange,
  isRunning,
  onStartIsoChange,
  onStopIsoChange,
  startIso,
  stopIso,
  timezone,
}: MobileTimeEntryTimeSectionProps): ReactElement {
  const { t } = useTranslation(["mobile", "tracking"]);
  const [timePickerOpen, setTimePickerOpen] = useState<"start" | "end" | null>(null);

  const duration = formatClockDuration(Math.max(0, durationSeconds), durationFormat);
  const pickerIso = timePickerOpen === "end" ? stopIso : startIso;
  const pickerHM = pickerIso
    ? getTimeZoneParts(new Date(pickerIso), timezone)
    : { hours: 0, minutes: 0 };
  const pickerSetter = timePickerOpen === "end" ? onStopIsoChange : onStartIsoChange;
  const pickerTitle =
    timePickerOpen === "end"
      ? t("editEndTime")
      : timePickerOpen === "start"
        ? t("editStartTime")
        : "";

  return (
    <>
      {timePickerOpen ? (
        <MobileTimePicker
          hour={pickerHM.hours}
          minute={pickerHM.minutes}
          onChange={(h, m) => {
            if (!pickerIso) return;
            const hhmm = `${String(h).padStart(2, "0")}:${String(m).padStart(2, "0")}`;
            const next = applyTimeInputValue(new Date(pickerIso), hhmm, timezone);
            if (next) pickerSetter(next.toISOString());
          }}
          onClose={() => setTimePickerOpen(null)}
          testId="mobile-time-picker"
          title={pickerTitle}
        />
      ) : null}

      <div className="mt-4 divide-y divide-[var(--track-border)] rounded-xl bg-[var(--track-panel)] px-4 py-1">
        <div className="flex min-h-14 items-center justify-between">
          <span className="text-[13px] text-[var(--track-text-muted)]">{t("start")}</span>
          <button
            aria-label={t("editStartTime")}
            className="min-h-11 min-w-20 rounded-lg bg-[var(--track-surface)] px-3 text-center text-base tabular-nums text-white outline-none transition active:opacity-70"
            data-testid="mobile-start-time-trigger"
            onClick={() => setTimePickerOpen("start")}
            style={{ fontFamily: "var(--font-mono), monospace" }}
            type="button"
          >
            {startIso ? toTimeInputValue(new Date(startIso), timezone) : "--:--"}
          </button>
        </div>
        <div className="flex min-h-14 items-center justify-between">
          <span className="text-[13px] text-[var(--track-text-muted)]">{t("end")}</span>
          <button
            aria-label={t("editEndTime")}
            className="min-h-11 min-w-20 rounded-lg bg-[var(--track-surface)] px-3 text-center text-base tabular-nums text-white outline-none transition active:opacity-70 disabled:opacity-50"
            data-testid="mobile-end-time-trigger"
            disabled={isRunning}
            onClick={() => setTimePickerOpen("end")}
            style={{ fontFamily: "var(--font-mono), monospace" }}
            type="button"
          >
            {stopIso ? toTimeInputValue(new Date(stopIso), timezone) : "--:--"}
          </button>
        </div>
        <div className="flex min-h-14 items-center justify-between">
          <span className="text-[13px] text-[var(--track-text-muted)]">{t("duration")}</span>
          {isRunning || !startIso ? (
            <span
              className={`text-[14px] tabular-nums ${
                invalidRange ? "text-[var(--track-danger-text)]" : "text-white"
              }`}
            >
              {duration}
            </span>
          ) : (
            <DurationInput
              ariaLabel={t("tracking:editDuration")}
              borderClassName="border-transparent focus:border-[var(--track-border)]"
              className={`-mr-1 h-11 w-[132px] rounded-lg border bg-[var(--track-accent-tint)] px-2 text-center text-lg font-semibold tabular-nums outline-none ${
                invalidRange ? "text-[var(--track-danger-text)]" : "text-white"
              }`}
              format={durationFormat}
              onCommit={(seconds) =>
                onStopIsoChange(
                  new Date(new Date(startIso).getTime() + seconds * 1000).toISOString(),
                )
              }
              seconds={Math.max(0, durationSeconds)}
              testId="mobile-duration-input"
            />
          )}
        </div>
        {invalidRange ? (
          <p className="pb-2 text-[12px] text-[var(--track-danger-text)]">{t("endBeforeStart")}</p>
        ) : null}
      </div>
    </>
  );
}
