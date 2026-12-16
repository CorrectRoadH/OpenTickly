import { type ReactElement, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";

import {
  buildCalendarEventLayouts,
  resolveLayoutKey,
  resolveMinutesSinceMidnight,
} from "../../features/tracking/calendar-layout.ts";
import {
  formatClockDuration,
  resolveEntryColor,
  resolveEntryDurationSeconds,
} from "../../features/tracking/overview-data.ts";
import type { GithubComTogglTogglApiInternalModelsTimeEntry } from "../../shared/api/generated/public-track/types.gen.ts";
import { useUserPreferences } from "../../shared/query/useUserPreferences.ts";

const HOUR_HEIGHT = 60; // px per hour
const TOTAL_MINUTES = 24 * 60;
const HOURS = Array.from({ length: 24 }, (_, i) => i);

type MobileCalendarDayTimelineProps = {
  entries: GithubComTogglTogglApiInternalModelsTimeEntry[];
  onEmptySlotTap?: (minutesFromMidnight: number) => void;
  onEntryTap?: (entry: GithubComTogglTogglApiInternalModelsTimeEntry) => void;
  timezone: string;
  viewDate?: Date;
};

export function MobileCalendarDayTimeline({
  entries,
  onEmptySlotTap,
  onEntryTap,
  timezone,
  viewDate,
}: MobileCalendarDayTimelineProps): ReactElement {
  const { t } = useTranslation("mobile");
  // Minute-resolution tick for running entry block position + current-time indicator
  const [nowMs, setNowMs] = useState(() => Math.floor(Date.now() / 60_000) * 60_000);
  useEffect(() => {
    const id = setInterval(() => {
      const next = Math.floor(Date.now() / 60_000) * 60_000;
      setNowMs((prev) => (prev === next ? prev : next));
    }, 5_000);
    return () => clearInterval(id);
  }, []);
  const { durationFormat } = useUserPreferences();
  const scrollRef = useRef<HTMLDivElement>(null);

  const layouts = buildCalendarEventLayouts(entries, timezone, nowMs, viewDate);

  // Current time position in the target timezone. Must use
  // `resolveMinutesSinceMidnight` (en-US + formatToParts) rather than
  // `Intl.DateTimeFormat(i18n.language, ...)` — CJK locales append unit
  // suffixes like "14时" that `Number(...)` turns into NaN, collapsing
  // the indicator onto the 00:00 row.
  const nowMinutes = resolveMinutesSinceMidnight(new Date(nowMs), timezone);

  // Scroll to current hour on mount
  useEffect(() => {
    if (scrollRef.current) {
      const targetY = Math.max(0, (nowMinutes / 60 - 1) * HOUR_HEIGHT);
      scrollRef.current.scrollTop = targetY;
    }
  }, []);

  // Track whether the current-time indicator is visible in the scroll
  // viewport so we can show a "jump to now" pill when it isn't.
  const [nowVisible, setNowVisible] = useState(true);
  useEffect(() => {
    const el = scrollRef.current;
    if (!el) return;
    function update() {
      const node = scrollRef.current;
      if (!node) return;
      const nowY = (nowMinutes / 60) * HOUR_HEIGHT;
      const top = node.scrollTop;
      const bottom = top + node.clientHeight;
      setNowVisible(nowY >= top + 20 && nowY <= bottom - 20);
    }
    update();
    el.addEventListener("scroll", update, { passive: true });
    return () => el.removeEventListener("scroll", update);
  }, [nowMinutes]);

  function scrollToNow() {
    const el = scrollRef.current;
    if (!el) return;
    el.scrollTo({ top: Math.max(0, (nowMinutes / 60 - 1) * HOUR_HEIGHT), behavior: "smooth" });
  }

  return (
    <div className="relative flex flex-1 flex-col overflow-hidden">
      {!nowVisible ? (
        <button
          aria-label={t("scrollToNow")}
          className="absolute bottom-3 left-1/2 z-20 flex min-h-9 -translate-x-1/2 items-center gap-1.5 rounded-full border border-[var(--track-border)] bg-[var(--track-panel)] px-4 py-1.5 text-[12px] font-medium text-[var(--track-text-accent)] shadow-lg transition active:scale-95"
          onClick={scrollToNow}
          type="button"
        >
          <span className="inline-block size-[6px] rounded-full bg-[var(--track-accent)]" />
          {t("now")}
        </button>
      ) : null}
      <div ref={scrollRef} className="min-h-0 flex-1 overflow-y-auto overscroll-contain">
        <div
          className="relative"
          onClick={(e) => {
            if (!onEmptySlotTap) return;
            // If the tap bubbled up from an entry button (or any element
            // inside one), ignore — that tap is for editing, not creating.
            if ((e.target as HTMLElement).closest("button")) return;
            const rect = (e.currentTarget as HTMLDivElement).getBoundingClientRect();
            const y = e.clientY - rect.top;
            // Snap to nearest 15-minute slot; clamp so the entry fits.
            const raw = Math.round((y / HOUR_HEIGHT) * 60);
            const snapped = Math.max(0, Math.min(TOTAL_MINUTES - 30, Math.round(raw / 15) * 15));
            onEmptySlotTap(snapped);
          }}
          style={{ height: (TOTAL_MINUTES / 60) * HOUR_HEIGHT }}
        >
          {/* Hour grid lines */}
          {HOURS.map((hour) => (
            <div
              key={hour}
              className="absolute left-14 right-2 border-t border-[var(--track-border)]"
              style={{ top: hour * HOUR_HEIGHT }}
            >
              <span className="absolute -top-[8px] -left-12 text-[11px] tabular-nums text-[var(--track-text-muted)]">
                {String(hour).padStart(2, "0")}:00
              </span>
            </div>
          ))}

          {/* Current time indicator — purely visual, must not block taps on
            entries that overlap "now" (e.g. an entry running across the
            current minute). Without `pointer-events-none` the red line's
            full-width div intercepts clicks targeting the entry button
            beneath it, breaking the mobile calendar editor flow on CI
            runs that happen to land inside the entry's time range. */}
          <div
            className="pointer-events-none absolute left-14 right-2 z-10 border-t-2 border-[var(--track-accent)]"
            style={{ top: (nowMinutes / 60) * HOUR_HEIGHT }}
          >
            <div className="absolute -left-1.5 -top-[5px] size-[8px] rounded-full bg-[var(--track-accent)]" />
          </div>

          {/* Time entries */}
          <div className="absolute bottom-0 left-14 right-2 top-0">
            {entries.map((entry, index) => {
              const key = resolveLayoutKey(entry, index);
              const layout = layouts.get(key);
              if (!layout) return null;

              const color = resolveEntryColor(entry);
              const seconds = resolveEntryDurationSeconds(entry, nowMs);
              const description = entry.description?.trim() || t("noDescription");

              return (
                <button
                  key={key}
                  aria-label={t("editTimeEntry", { description })}
                  className="absolute flex flex-col items-stretch overflow-hidden rounded-md border-l-[3px] px-1.5 py-0.5 text-left"
                  onClick={() => onEntryTap?.(entry)}
                  type="button"
                  style={{
                    top: (layout.top / 60) * HOUR_HEIGHT,
                    // 24px is the WCAG 2.2 minimum touch target.
                    height: Math.max(24, (layout.height / 60) * HOUR_HEIGHT),
                    left: `${layout.left}%`,
                    width: `${layout.width}%`,
                    borderColor: color,
                    backgroundColor: `color-mix(in srgb, ${color} 24%, var(--track-panel))`,
                  }}
                >
                  <p className="truncate text-xs font-medium leading-tight">{description}</p>
                  {entry.project_name && layout.height >= 56 ? (
                    <p className="truncate text-[11px] text-[var(--track-text-muted)]">
                      {entry.project_name}
                    </p>
                  ) : null}
                  {layout.height >= 34 ? (
                    <p className="mt-auto text-[10px] leading-tight tabular-nums">
                      {formatClockDuration(seconds, durationFormat)}
                    </p>
                  ) : null}
                </button>
              );
            })}
          </div>
        </div>
      </div>
    </div>
  );
}
