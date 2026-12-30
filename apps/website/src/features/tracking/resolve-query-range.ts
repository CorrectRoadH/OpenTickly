import { addCalendarDays, formatCalendarDate } from "../../shared/lib/calendar-date.ts";
import type { TimerViewMode } from "./timer-view-mode.ts";

export interface TrackQueryRange {
  startDate: string;
  endDate: string;
}

export function getRecentTimeEntryRange(days: number, now: Date = new Date()): TrackQueryRange {
  const end = new Date(now);
  end.setDate(end.getDate() + 1);
  const start = new Date(now);
  start.setDate(start.getDate() - days);
  return {
    endDate: formatCalendarDate(end),
    startDate: formatCalendarDate(start),
  };
}

export type QueryRangeMode = "week" | "rolling";

export interface ResolveQueryRangeInput {
  /** "week" = use weekRange (calendar/timesheet style); "rolling" = always use last-N-days window. */
  rangeMode: QueryRangeMode;
  view: TimerViewMode;
  listDateRange: TrackQueryRange | null;
  weekRange: TrackQueryRange;
  daysLoaded: number;
  today: Date;
}

/**
 * Decides which date range to fetch time entries for.
 *
 * Context: on Monday, `weekRange` starts on today, so any "previous day"
 * entries from the prior week are excluded. Callers that want a rolling
 * window (e.g. mobile timer) should pass rangeMode="rolling".
 */
export function resolveTimeEntryQueryRange(input: ResolveQueryRangeInput): TrackQueryRange {
  const { rangeMode, view, listDateRange, weekRange, daysLoaded, today } = input;

  if (listDateRange) return listDateRange;

  if (rangeMode === "rolling" || view === "list") {
    return getRecentTimeEntryRange(daysLoaded, today);
  }

  if (view === "calendar") {
    return {
      ...weekRange,
      startDate: addCalendarDays(weekRange.startDate, -1),
    };
  }

  return weekRange;
}
