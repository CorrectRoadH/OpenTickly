import { type ReactElement, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { formatClockDuration, formatDateKey } from "../../features/tracking/overview-data.ts";
import {
  formatTrackQueryDate,
  getWeekStart,
  resolveShortcutRange,
  shiftWeek,
} from "../../features/tracking/week-range.ts";
import { useWorkspaceData } from "../../features/tracking/useWorkspaceData.ts";
import type { GithubComTogglTogglApiInternalModelsTimeEntry as Entry } from "../../shared/api/generated/public-track/types.gen.ts";
import { useUserPreferences } from "../../shared/query/useUserPreferences.ts";
import { useTimeEntriesQuery } from "../../shared/query/web-shell.ts";
import { calendarDay, calendarSegments } from "./MobileCalendarDay.ts";
import { MobileCalendarDayTimeline } from "./MobileCalendarDayTimeline.tsx";
import { MobileDayStrip } from "./MobileDayStrip.tsx";
import { MobileTimeEntryEditor } from "./MobileTimeEntryEditor.tsx";

type Selection = { entry: Entry; mode?: "create"; originalEntry?: Entry };
export function MobileCalendarPage(): ReactElement {
  const { t, i18n } = useTranslation("mobile");
  const { durationFormat, beginningOfWeek } = useUserPreferences();
  const { workspaceId, timezone } = useWorkspaceData();
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 30000);
    return () => clearInterval(timer);
  }, []);
  const today = formatDateKey(new Date(now), timezone);
  const [selected, setSelected] = useState<string>();
  const selectedKey = selected ?? today;
  const day = calendarDay(selectedKey, timezone);
  // Navigation helpers operate on civil dates. Only the day boundaries
  // and times on the timeline represent actual instants.
  const selectedDate = new Date(selectedKey + "T12:00:00");
  const [editing, setEditing] = useState<Selection | null>(null);
  // v9 filters by start, not overlap. A record spanning the entire week
  // can begin arbitrarily far before it.
  const { startDate } = resolveShortcutRange("all-dates");
  const through = shiftWeek(
    getWeekStart(
      selectedKey < today ? new Date(today + "T12:00:00") : selectedDate,
      beginningOfWeek,
    ),
    1,
  );
  const query = useTimeEntriesQuery({
    workspaceId,
    startDate,
    endDate: formatTrackQueryDate(through),
    refetchInterval: false,
  });
  const entries = (query.data ?? []).filter(
    (entry) => (entry.workspace_id ?? entry.wid) === workspaceId,
  );
  const segments = calendarSegments(entries, day, now);
  const seconds = segments.reduce((sum, segment) => sum + segment.seconds, 0);

  function createDraft(minutes: number) {
    const start = day.start + minutes * 60000;
    setEditing({
      mode: "create",
      entry: {
        workspace_id: workspaceId,
        duration: 1800,
        start: new Date(start).toISOString(),
        stop: new Date(start + 1800000).toISOString(),
      },
    });
  }

  return (
    <div className="flex h-full flex-col" data-testid="mobile-calendar-page">
      <div className="flex items-center justify-between px-4 pb-1 text-sm font-semibold">
        <time dateTime={selectedKey}>
          {new Date(day.start).toLocaleDateString(i18n.language, {
            weekday: "long",
            month: "short",
            day: "numeric",
            timeZone: timezone,
          })}
        </time>
        {query.isSuccess ? (
          <span className="tabular-nums">{formatClockDuration(seconds, durationFormat)}</span>
        ) : null}
      </div>
      <MobileDayStrip
        selectedDate={selectedDate}
        today={new Date(today + "T12:00:00")}
        onSelectDate={(date) => setSelected(formatTrackQueryDate(date))}
        weekStartsOn={beginningOfWeek}
      />
      {query.isSuccess && segments.length === 0 ? (
        <p
          className="px-4 pt-2 text-center text-[11px] text-[var(--track-text-muted)]"
          data-testid="mobile-calendar-empty-hint"
        >
          {t("tapSlotToCreate")}
        </p>
      ) : null}
      <MobileCalendarDayTimeline
        day={day}
        now={now}
        segments={segments}
        onEmptySlotTap={createDraft}
        onEntryTap={(entry, originalEntry) => setEditing({ entry, originalEntry })}
        timezone={timezone}
      />
      {editing ? <MobileTimeEntryEditor {...editing} onClose={() => setEditing(null)} /> : null}
    </div>
  );
}
