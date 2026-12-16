import { type ReactElement } from "react";
import { useTranslation } from "react-i18next";

import { getWeekDaysForDate, shiftWeek } from "../../features/tracking/week-range.ts";
import { ChevronRightIcon } from "../../shared/ui/icons.tsx";

type MobileDayStripProps = {
  selectedDate: Date;
  today: Date;
  onSelectDate: (date: Date) => void;
  weekStartsOn?: number;
};

export function MobileDayStrip({
  selectedDate,
  today,
  onSelectDate,
  weekStartsOn = 1,
}: MobileDayStripProps): ReactElement {
  const { t } = useTranslation("mobile");
  const weekDays = getWeekDaysForDate(selectedDate, weekStartsOn);
  const dayKeys = [
    "sunday",
    "monday",
    "tuesday",
    "wednesday",
    "thursday",
    "friday",
    "saturday",
  ] as const;

  function handleShift(delta: number) {
    onSelectDate(shiftWeek(selectedDate, delta));
  }

  const todayStr = today.toDateString();
  const selectedStr = selectedDate.toDateString();

  return (
    <div className="flex items-center shrink-0 border-b border-[var(--track-border)] px-1 pb-2">
      <button
        aria-label={t("previousWeek")}
        className="flex h-11 w-7 shrink-0 items-center justify-center rounded-full text-[var(--track-text-muted)] transition hover:text-white active:bg-white/5"
        onClick={() => handleShift(-1)}
        type="button"
      >
        <ChevronRightIcon className="size-4 rotate-180" />
      </button>

      <div className="flex min-w-0 flex-1 gap-0.5">
        {weekDays.map((day) => {
          const dayStr = day.toDateString();
          const isSelected = dayStr === selectedStr;
          const isToday = dayStr === todayStr;

          return (
            <button
              key={dayStr}
              aria-pressed={isSelected}
              className={`flex min-h-[44px] min-w-0 flex-1 flex-col items-center justify-center gap-1 py-1 transition active:scale-95 ${
                isSelected
                  ? "text-[var(--track-text-accent)]"
                  : isToday
                    ? "text-[var(--track-text-accent)] hover:bg-white/5"
                    : "text-[var(--track-text-muted)] hover:bg-white/5 hover:text-white"
              }`}
              onClick={() => onSelectDate(day)}
              type="button"
            >
              <span className="text-[11px] font-medium">{t(dayKeys[day.getDay()])}</span>
              <span
                className={`grid size-7 place-items-center rounded-full text-[15px] leading-none ${isSelected ? "bg-[var(--track-accent-tint)] font-bold" : ""}`}
              >
                {day.getDate()}
              </span>
            </button>
          );
        })}
      </div>

      <button
        aria-label={t("nextWeek")}
        className="flex h-11 w-7 shrink-0 items-center justify-center rounded-full text-[var(--track-text-muted)] transition hover:text-white active:bg-white/5"
        onClick={() => handleShift(1)}
        type="button"
      >
        <ChevronRightIcon className="size-4" />
      </button>
    </div>
  );
}
