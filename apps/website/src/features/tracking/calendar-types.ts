import { dateFnsLocalizer } from "react-big-calendar";

import type { GithubComTogglTogglApiInternalModelsTimeEntry } from "../../shared/api/generated/public-track/types.gen.ts";
import type { TimeFormat } from "./overview-data.ts";
import type { CalendarSubview } from "./timer-view-mode.ts";
import { format } from "date-fns/format";
import { getDay } from "date-fns/getDay";
import { parse } from "date-fns/parse";
import { startOfWeek } from "date-fns/startOfWeek";
import { enUS } from "date-fns/locale/en-US";

export type CalendarEvent = {
  allDay: false;
  end: Date;
  entry: GithubComTogglTogglApiInternalModelsTimeEntry;
  id: number;
  resource: {
    color: string;
    isDraft: boolean;
    isLocked: boolean;
    isRunning: boolean;
  };
  start: Date;
  title: string;
};

export type CalendarContextMenuAction =
  | "copy-description"
  | "copy-start-link"
  | "delete"
  | "duplicate"
  | "favorite"
  | "go-to-project"
  | "split";

export type CalendarViewProps = {
  calendarHours?: "all" | "business";
  draftEntry?: GithubComTogglTogglApiInternalModelsTimeEntry | null;
  entries: GithubComTogglTogglApiInternalModelsTimeEntry[];
  isEntryFavorited?: (entry: GithubComTogglTogglApiInternalModelsTimeEntry) => boolean;
  onContextMenuAction?: (
    entry: GithubComTogglTogglApiInternalModelsTimeEntry,
    action: CalendarContextMenuAction,
  ) => void;
  onContinueEntry?: (entry: GithubComTogglTogglApiInternalModelsTimeEntry) => void;
  onMoveEntry?: (entryId: number, minutesDelta: number) => void;
  onEditEntry?: (entry: GithubComTogglTogglApiInternalModelsTimeEntry, anchorRect: DOMRect) => void;
  onResizeEntry?: (entryId: number, edge: "start" | "end", minutesDelta: number) => void;
  onSelectSlot?: (slot: { end: Date; start: Date }) => void;
  onSelectSubviewDate?: (dateIso: string) => void;
  onStartEntry?: () => void;
  runningEntry?: GithubComTogglTogglApiInternalModelsTimeEntry | null;
  selectedSubviewDateIso?: string;
  subview?: CalendarSubview;
  timeFormat?: TimeFormat;
  timezone: string;
  weekDays: Date[];
  weekStartsOn?: 0 | 1 | 2 | 3 | 4 | 5 | 6;
};

export function splitAtMidnight(start: Date, end: Date, visibleDays: readonly Date[]) {
  const segments: Array<{ end: Date; start: Date }> = [];
  if (!(start <= end)) return segments;

  for (const day of visibleDays) {
    const dayStart = new Date(day).setHours(0, 0, 0, 0);
    const nextMidnight = new Date(day).setHours(24, 0, 0, 0);
    if (start.getTime() >= nextMidnight || end.getTime() <= dayStart) continue;
    segments.push({
      start: new Date(Math.max(start.getTime(), dayStart)),
      end: new Date(Math.min(end.getTime(), nextMidnight - 1)),
    });
  }

  return segments;
}

export function buildCalendarLocalizer(weekStartsOn: 0 | 1 | 2 | 3 | 4 | 5 | 6 = 1) {
  return dateFnsLocalizer({
    format,
    getDay,
    locales: { "en-US": enUS },
    parse,
    startOfWeek: (date: Date) => startOfWeek(date, { weekStartsOn }),
  });
}

export function formatDateIso(date: Date): string {
  const year = date.getFullYear();
  const month = String(date.getMonth() + 1).padStart(2, "0");
  const day = String(date.getDate()).padStart(2, "0");
  return `${year}-${month}-${day}`;
}

export function formatDayTotal(totalSeconds: number): string {
  const hours = Math.floor(totalSeconds / 3600);
  const minutes = String(Math.floor((totalSeconds % 3600) / 60)).padStart(2, "0");
  const seconds = String(totalSeconds % 60).padStart(2, "0");
  return `${hours}:${minutes}:${seconds}`;
}

export function isRunningTimeEntry(entry: GithubComTogglTogglApiInternalModelsTimeEntry): boolean {
  return !entry.stop && typeof entry.duration === "number" && entry.duration < 0;
}

/** Blend with the active theme surface; CSS updates immediately on theme changes. */
export function colorToOverlay(color: string, weight = 0.15): string {
  return `color-mix(in srgb, ${color || "var(--track-accent)"} ${weight * 100}%, var(--track-surface))`;
}
