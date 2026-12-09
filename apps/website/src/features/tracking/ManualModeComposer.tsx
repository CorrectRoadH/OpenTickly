import { type ReactElement, useState } from "react";
import { useTranslation } from "react-i18next";

import { DatePickerButton } from "../../shared/ui/DatePickerButton.tsx";
import { PlusIcon } from "../../shared/ui/icons.tsx";
import { durationRangeEndingAt, durationRangeStartingAt } from "./duration-input.ts";
import { type DurationCommitTrigger, DurationInput } from "./DurationInput.tsx";
import type { DurationFormat } from "./overview-data.ts";
import { buildDateInTimeZone, toTimeInputValue } from "./time-entry-editor-utils.ts";

interface ManualModeComposerProps {
  durationFormat?: DurationFormat;
  onAddTimeEntry: (start: Date, stop: Date) => void;
  timezone: string;
}

/**
 * Renders the manual mode time entry composer that replaces the live timer
 * and start/stop button. Shows start time, date picker, arrow, stop time,
 * an editable duration field, and an "Add time entry" button.
 */
export function ManualModeComposer({
  durationFormat = "improved",
  onAddTimeEntry,
  timezone,
}: ManualModeComposerProps): ReactElement {
  const { t } = useTranslation("tracking");
  const now = new Date();

  const [startTime, setStartTime] = useState(() => toTimeInputValue(now, timezone));
  const [stopTime, setStopTime] = useState(() => toTimeInputValue(now, timezone));
  const [startDate, setStartDate] = useState(() => formatDateISO(now, timezone));
  const [stopDate, setStopDate] = useState(() => formatDateISO(now, timezone));
  const [startEdited, setStartEdited] = useState(false);
  const [stopEdited, setStopEdited] = useState(false);

  /**
   * Auto-bump stop date to the next day when stop time is earlier than start
   * time on the same date (cross-midnight scenario, e.g. 23:00 -> 01:00).
   */
  const effectiveStopDate = (() => {
    if (startDate !== stopDate) return stopDate;
    if (startTime && stopTime && stopTime <= startTime) {
      const nextDay = new Date(startDate + "T00:00:00Z");
      nextDay.setUTCDate(nextDay.getUTCDate() + 1);
      return nextDay.toISOString().slice(0, 10);
    }
    return stopDate;
  })();

  const start = parseLocalDateTime(startDate, startTime, timezone);
  const stop = parseLocalDateTime(effectiveStopDate, stopTime, timezone);
  const durationSeconds = start && stop ? (stop.getTime() - start.getTime()) / 1000 : 0;

  const handleAdd = () => {
    if (start && stop && durationSeconds > 0) onAddTimeEntry(start, stop);
  };

  const handleDurationCommit = (seconds: number, trigger: DurationCommitTrigger) => {
    const range = stopEdited
      ? durationRangeEndingAt(stop ?? new Date(), seconds)
      : startEdited && start
        ? durationRangeStartingAt(start, seconds)
        : durationRangeEndingAt(new Date(), seconds);

    setStartDate(formatDateISO(range.start, timezone));
    setStartTime(toTimeInputValue(range.start, timezone));
    setStopDate(formatDateISO(range.stop, timezone));
    setStopTime(toTimeInputValue(range.stop, timezone));
    if (trigger === "enter") onAddTimeEntry(range.start, range.stop);
  };

  return (
    <div className="flex items-center gap-2" data-testid="manual-mode-composer">
      <div className="flex items-center gap-1">
        <input
          aria-label={t("startTime")}
          className="h-8 w-[80px] rounded border border-[var(--track-border)] bg-transparent px-2 text-center text-[14px] tabular-nums text-white outline-none transition focus:border-white"
          data-testid="manual-start-time"
          onChange={(event) => {
            setStartTime(event.target.value);
            setStartEdited(true);
          }}
          type="time"
          value={startTime}
        />
        <DatePickerButton
          ariaLabel={t("pickStartDate")}
          className="flex h-8 items-center gap-1 rounded border border-[var(--track-border)] bg-transparent px-2 text-[12px] text-[var(--track-text-muted)] transition hover:border-white hover:text-white"
          onChange={(v) => {
            if (v) {
              setStartDate(v);
              setStartEdited(true);
            }
          }}
          testId="manual-start-date-button"
          value={startDate}
        />
      </div>

      <span
        className="text-[14px] text-[var(--track-text-muted)]"
        data-testid="manual-arrow-separator"
      >
        &rarr;
      </span>

      <div className="flex items-center gap-1">
        <input
          aria-label={t("stopTime")}
          className="h-8 w-[80px] rounded border border-[var(--track-border)] bg-transparent px-2 text-center text-[14px] tabular-nums text-white outline-none transition focus:border-white"
          data-testid="manual-stop-time"
          onChange={(event) => {
            setStopTime(event.target.value);
            setStopEdited(true);
          }}
          type="time"
          value={stopTime}
        />
        <DatePickerButton
          ariaLabel={t("pickStopDate")}
          className="flex h-8 items-center gap-1 rounded border border-[var(--track-border)] bg-transparent px-2 text-[12px] text-[var(--track-text-muted)] transition hover:border-white hover:text-white"
          onChange={(v) => {
            if (v) {
              setStopDate(v);
              setStopEdited(true);
            }
          }}
          testId="manual-stop-date-button"
          value={effectiveStopDate}
        />
      </div>

      <DurationInput
        ariaLabel={t("editDuration")}
        borderClassName="border-[var(--track-border)] focus:border-white"
        className="h-8 w-[84px] rounded border bg-transparent px-2 text-center text-[12px] tabular-nums text-white outline-none transition"
        format={durationFormat}
        onCommit={handleDurationCommit}
        seconds={Math.max(0, durationSeconds)}
        testId="manual-duration"
      />

      <button
        aria-label={t("addTimeEntry")}
        className="flex size-[42px] items-center justify-center rounded-full bg-[var(--track-accent)] text-white shadow-[inset_0_0_0_1px_var(--track-border-soft)] transition hover:brightness-110"
        data-testid="manual-add-button"
        disabled={durationSeconds <= 0}
        onClick={handleAdd}
        type="button"
      >
        <PlusIcon className="size-5" />
      </button>
    </div>
  );
}

function formatDateISO(date: Date, timezone: string): string {
  const formatter = new Intl.DateTimeFormat("en-CA", {
    day: "2-digit",
    month: "2-digit",
    timeZone: timezone,
    year: "numeric",
  });
  return formatter.format(date);
}

function parseLocalDateTime(date: string, time: string, timezone: string): Date | null {
  if (!date || !time) return null;
  const [year, month, day] = date.split("-").map(Number);
  const [hours, minutes] = time.split(":").map(Number);
  const instant = buildDateInTimeZone({ year, month, day, hours, minutes }, timezone);
  // A clock change can skip the requested local time.
  return toTimeInputValue(instant, timezone) === time && formatDateISO(instant, timezone) === date
    ? instant
    : null;
}
