import { useTranslation } from "react-i18next";
import { ChevronRightIcon } from "../../shared/ui/icons.tsx";
import { getDateRangeForPeriod, shiftWeekRange } from "../shell/reports-date-utils.ts";

export type Period = "reportDay" | "reportWeek" | "reportMonth";

export function reportRange(period: Period, date: string, weekStartsOn: number) {
  if (period === "reportDay") return { startDate: date, endDate: date };
  return getDateRangeForPeriod(
    period === "reportWeek" ? "this_week" : "this_month",
    "UTC",
    weekStartsOn,
    new Date(date + "T00:00:00Z"),
  );
}

export function MobileReportPeriod({
  period,
  date,
  today,
  weekStartsOn,
  onDate,
  onPeriod,
}: {
  period: Period;
  date: string;
  today: string;
  weekStartsOn: number;
  onDate: (value: string) => void;
  onPeriod: (period: Period) => void;
}) {
  const { t } = useTranslation("mobile");
  const range = reportRange(period, date, weekStartsOn);
  function step(direction: "prev" | "next") {
    if (period === "reportMonth") {
      const first = new Date(range.startDate + "T00:00:00Z");
      first.setUTCMonth(first.getUTCMonth() + (direction === "prev" ? -1 : 1));
      onDate(first.toISOString().slice(0, 10));
    } else onDate(shiftWeekRange(range, direction).startDate);
  }
  return (
    <div className="space-y-2">
      <div className="grid grid-cols-3 rounded-xl bg-[var(--track-panel)] p-1 text-sm">
        {(["reportDay", "reportWeek", "reportMonth"] as const).map((key) => (
          <button
            type="button"
            key={key}
            aria-pressed={period === key}
            onClick={() => onPeriod(key)}
            className="min-h-11 rounded-lg px-1 [overflow-wrap:anywhere] aria-pressed:bg-[var(--track-accent-tint)] aria-pressed:font-semibold"
          >
            {t(key)}
          </button>
        ))}
      </div>
      <div className="flex items-center justify-between rounded-xl border border-[var(--track-border)]">
        <button
          type="button"
          className="grid size-11 shrink-0 place-items-center"
          aria-label={t("reportPrevious")}
          onClick={() => step("prev")}
        >
          <ChevronRightIcon className="size-4 rotate-180" />
        </button>
        <input
          className="h-11 min-w-0 flex-1 bg-transparent text-center text-base"
          aria-label={t("reportDate")}
          type="date"
          value={date}
          min="0001-01-01"
          max="9999-12-31"
          onChange={(event) => {
            if (event.currentTarget.value && event.currentTarget.validity.valid)
              onDate(event.currentTarget.value);
          }}
        />
        <button
          type="button"
          className="grid size-11 shrink-0 place-items-center"
          aria-label={t("reportNext")}
          onClick={() => step("next")}
        >
          <ChevronRightIcon className="size-4" />
        </button>
      </div>
      <div className="flex items-center justify-between gap-2 text-xs">
        <span aria-live="polite" className="tabular-nums">
          {range.startDate}
          {range.startDate !== range.endDate && " – " + range.endDate}
        </span>
        <button
          type="button"
          className="min-h-11 px-2 font-medium text-[var(--track-accent-text)]"
          onClick={() => onDate(today)}
        >
          {t("today")}
        </button>
      </div>
    </div>
  );
}
