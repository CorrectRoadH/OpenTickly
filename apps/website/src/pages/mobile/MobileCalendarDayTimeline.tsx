import { type ReactElement, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { formatClockDuration, resolveEntryColor } from "../../features/tracking/overview-data.ts";
import { toTimeInputValue } from "../../features/tracking/time-entry-editor-utils.ts";
import type { GithubComTogglTogglApiInternalModelsTimeEntry as Entry } from "../../shared/api/generated/public-track/types.gen.ts";
import { useUserPreferences } from "../../shared/query/useUserPreferences.ts";
import type { CalendarDay, calendarSegments } from "./MobileCalendarDay.ts";
import { useCalendarGestures } from "./MobileCalendarGestures.ts";

type Props = {
  day: CalendarDay;
  now: number;
  segments: ReturnType<typeof calendarSegments>;
  onEmptySlotTap: (minutes: number) => void;
  onEntryTap: (entry: Entry, original?: Entry) => void;
  timezone: string;
};

export function MobileCalendarDayTimeline({
  day,
  now,
  segments,
  onEmptySlotTap,
  onEntryTap,
  timezone,
}: Props): ReactElement {
  const { t } = useTranslation("mobile");
  const { durationFormat } = useUserPreferences();
  const scrollRef = useRef<HTMLDivElement>(null);
  const nowMinutes = Math.floor((now - day.start) / 60000);
  const today = nowMinutes >= 0 && nowMinutes < day.minutes;
  const [nowVisible, setNowVisible] = useState(true);
  const gestures = useCalendarGestures(day.minutes, onEmptySlotTap, onEntryTap);
  useEffect(() => {
    const el = scrollRef.current;
    if (el && today) el.scrollTop = Math.max(0, nowMinutes - 60);
  }, []);
  useEffect(() => {
    const el = scrollRef.current;
    if (!el || !today) return;
    function update() {
      const node = scrollRef.current;
      if (!node) return;
      setNowVisible(
        nowMinutes >= node.scrollTop + 20 && nowMinutes <= node.scrollTop + node.clientHeight - 20,
      );
    }
    update();
    el.addEventListener("scroll", update, { passive: true });
    return () => el.removeEventListener("scroll", update);
  }, [today, nowMinutes]);
  const clock = (minute: number) =>
    toTimeInputValue(new Date(day.start + minute * 60000), timezone);
  return (
    <div className="relative flex flex-1 flex-col overflow-hidden">
      {today && !nowVisible ? (
        <button
          aria-label={t("scrollToNow")}
          className="absolute bottom-3 left-1/2 z-20 flex min-h-9 -translate-x-1/2 items-center gap-1.5 rounded-full border border-[var(--track-border)] bg-[var(--track-panel)] px-4 py-1.5 text-[12px] font-medium text-[var(--track-text-accent)] shadow-lg transition active:scale-95 motion-reduce:transition-none"
          onClick={() =>
            scrollRef.current?.scrollTo({
              top: Math.max(0, nowMinutes - 60),
              behavior: window.matchMedia("(prefers-reduced-motion: reduce)").matches
                ? "instant"
                : "smooth",
            })
          }
          type="button"
        >
          <span className="inline-block size-[6px] rounded-full bg-[var(--track-accent)]" />
          {t("now")}
        </button>
      ) : null}
      <div ref={scrollRef} className="min-h-0 flex-1 overflow-y-auto overscroll-contain">
        <div
          className="relative select-none overflow-hidden"
          style={{ height: day.minutes }}
          onContextMenu={(e) => e.preventDefault()}
        >
          {Array.from({ length: Math.ceil(day.minutes / 60) }, (_, index) => {
            const minute = index * 60;
            const time = clock(minute);
            return (
              <button
                key={minute}
                type="button"
                aria-label={t("calendarSlot", { time })}
                className="absolute inset-x-0 touch-pan-y text-left focus-visible:outline-offset-[-2px]"
                style={{ top: minute, height: Math.min(60, day.minutes - minute) }}
                {...gestures.slot(minute)}
              >
                <span className="absolute left-14 right-2 top-0 border-t border-[var(--track-border)]" />
                <span
                  className="absolute left-2 text-[11px] tabular-nums text-[var(--track-text-muted)]"
                  style={{ top: minute ? -8 : 0 }}
                >
                  {time}
                </span>
              </button>
            );
          })}
          {today ? (
            <div
              className="pointer-events-none absolute left-14 right-2 z-10 border-t-2 border-[var(--track-accent)]"
              style={{ top: nowMinutes }}
            >
              <div className="absolute -left-1.5 -top-[5px] size-[8px] rounded-full bg-[var(--track-accent)]" />
            </div>
          ) : null}
          <div className="pointer-events-none absolute bottom-0 left-14 right-2 top-0">
            {segments.map(({ entry, key, top, height, width, left, seconds }) => {
              const color = resolveEntryColor(entry);
              const description = entry.description?.trim() || t("noDescription");
              const delta = gestures.preview?.entry === entry ? gestures.preview.delta : 0;
              return (
                <button
                  key={key}
                  aria-label={t("editTimeEntry", { description })}
                  className="pointer-events-auto absolute flex flex-col items-stretch overflow-hidden rounded-md border-l-[3px] px-1.5 py-0.5 text-left"
                  type="button"
                  {...gestures.block(entry)}
                  style={{
                    top: Math.min(top, day.minutes - 24),
                    height: Math.max(24, height),
                    left: left + "%",
                    width: width + "%",
                    touchAction: entry.stop ? "none" : "pan-y",
                    transform: delta ? "translateY(" + delta + "px)" : undefined,
                    zIndex: delta ? 15 : undefined,
                    borderColor: color,
                    backgroundColor: "color-mix(in srgb, " + color + " 24%, var(--track-panel))",
                  }}
                >
                  <span className="truncate text-xs font-medium leading-tight">
                    {delta ? clock(top + delta) + " · " : null}
                    {description}
                  </span>
                  {entry.project_name && height >= 56 ? (
                    <span className="truncate text-[11px] text-[var(--track-text-muted)]">
                      {entry.project_name}
                    </span>
                  ) : null}
                  {height >= 34 ? (
                    <span className="mt-auto text-[10px] leading-tight tabular-nums">
                      {formatClockDuration(seconds, durationFormat)}
                    </span>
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
