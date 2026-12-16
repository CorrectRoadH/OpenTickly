import {
  buildCalendarEventLayouts,
  resolveLayoutKey,
} from "../../features/tracking/calendar-layout.ts";
import { buildDateInTimeZone } from "../../features/tracking/time-entry-editor-utils.ts";
import type { GithubComTogglTogglApiInternalModelsTimeEntry as Entry } from "../../shared/api/generated/public-track/types.gen.ts";

export function calendarDay(key: string, timezone: string) {
  const [year, month, day] = key.split("-").map(Number);
  const midnight = (offset: number) =>
    buildDateInTimeZone(
      { year, month, day: day + offset, hours: 0, minutes: 0 },
      timezone,
    ).getTime();
  const start = midnight(0);
  const end = midnight(1);
  return { start, end, minutes: (end - start) / 60000 };
}
export type CalendarDay = ReturnType<typeof calendarDay>;

export function calendarSegments(entries: Entry[], day: CalendarDay, now: number) {
  const segments = entries.flatMap((entry) => {
    if (!entry.start) return [];
    const from = Date.parse(entry.start);
    const until = entry.stop
      ? Date.parse(entry.stop)
      : (entry.duration ?? -1) < 0
        ? now
        : from + (entry.duration ?? 0) * 1000;
    const start = Math.max(day.start, from);
    const end = Math.min(day.end, until);
    if (!(end > start)) return [];
    return [
      {
        entry,
        top: (start - day.start) / 60000,
        height: (end - start) / 60000,
        seconds: Math.round((end - start) / 1000),
      },
    ];
  });
  // The shared column allocator works on a 24-hour clock. Project elapsed
  // minutes onto that clock only for collision detection on longer days.
  const scale = Math.min(1, 1440 / day.minutes);
  const projected = segments.map(({ entry, top, height }) => ({
    id: entry.id,
    start: new Date(Math.floor(top * scale) * 60000).toISOString(),
    stop: new Date(Math.ceil((top + height) * scale) * 60000).toISOString(),
  }));
  const layouts = buildCalendarEventLayouts(projected, "UTC", now);
  return segments.map((segment, index) => {
    const key = resolveLayoutKey(projected[index], index);
    const { left, width } = layouts.get(key)!;
    return { ...segment, key, left, width };
  });
}

export function shiftEntry(entry: Entry, minutes: number) {
  if (!entry.start || !entry.stop) return null;
  const start = Date.parse(entry.start);
  const stop = Date.parse(entry.stop);
  if (!(stop > start)) return null;
  const shift = (ms: number) => new Date(ms + minutes * 60000).toISOString();
  return { ...entry, start: shift(start), stop: shift(stop) };
}
