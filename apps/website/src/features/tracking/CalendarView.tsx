import { type ReactElement, useEffect, useState } from "react";
import { startOfDay } from "date-fns/startOfDay";
import { Calendar, Views } from "react-big-calendar";
import withDragAndDropModule from "react-big-calendar/lib/addons/dragAndDrop";
import type { EventProps, SlotInfo } from "react-big-calendar";
import type { EventInteractionArgs } from "react-big-calendar/lib/addons/dragAndDrop";
import "./calendar.css";
import { useCalendarScroll } from "./useCalendarScroll.ts";
import { calendarDayLayout } from "./calendar-day-layout.ts";
import { CalendarEntryContextMenu } from "./CalendarEntryContextMenu.tsx";
import type { GithubComTogglTogglApiInternalModelsTimeEntry } from "../../shared/api/generated/public-track/types.gen.ts";
import type { CalendarEvent, CalendarViewProps } from "./calendar-types.ts";
import { buildCalendarLocalizer, formatDateIso } from "./calendar-types.ts";
export type { CalendarContextMenuAction } from "./calendar-types.ts";
import {
  CalendarDayColumnWrapper,
  CalendarStartEntryContext,
} from "./CalendarDayColumnWrapper.tsx";
import { CalendarDayHeader, CalendarHeaders, useCalendarToday } from "./CalendarDayHeader.tsx";
import { CalendarEventCard } from "./CalendarEventCard.tsx";
import { buildDailyTotals, buildEvents } from "./calendar-events-builder.ts";
import { formatClockTime } from "./overview-data.ts";
import { getWeekDaysForDate } from "./week-range.ts";

const withDragAndDrop =
  typeof withDragAndDropModule === "function"
    ? withDragAndDropModule
    : (
        withDragAndDropModule as {
          default?: typeof withDragAndDropModule;
        }
      ).default;

if (!withDragAndDrop) {
  throw new Error("react-big-calendar drag-and-drop addon failed to load");
}

const DnDCalendar = withDragAndDrop<CalendarEvent>(Calendar);

export function CalendarView(props: CalendarViewProps): ReactElement {
  const today = useCalendarToday();
  const isDayView = props.subview === "day";
  const calendarDate =
    isDayView && props.selectedSubviewDateIso
      ? new Date(`${props.selectedSubviewDateIso}T00:00:00`)
      : (props.weekDays[0] ?? today);
  const visibleDays = isDayView ? [calendarDate] : props.weekDays;
  const headerDates = isDayView
    ? [startOfDay(calendarDate)]
    : getWeekDaysForDate(calendarDate, props.weekStartsOn);

  return (
    <CalendarHeaders
      dates={headerDates}
      dailyTotals={buildDailyTotals(props.entries, props.weekDays, props.timezone)}
      timezone={props.timezone}
      today={today}
    >
      <CalendarGrid {...props} calendarDate={calendarDate} visibleDays={visibleDays} />
    </CalendarHeaders>
  );
}

function CalendarGrid({
  calendarDate,
  calendarHours = "all",
  draftEntry,
  entries,
  isEntryFavorited,
  onContextMenuAction,
  onContinueEntry,
  onMoveEntry,
  onEditEntry,
  onResizeEntry,
  onSelectSlot,
  onSelectSubviewDate,
  onStartEntry,
  runningEntry,
  subview = "week",
  timeFormat = "h:mm A",
  timezone,
  visibleDays,
  weekStartsOn = 1,
}: CalendarViewProps & { calendarDate: Date; visibleDays: readonly Date[] }): ReactElement {
  const [nowMinuteMs, setNowMinuteMs] = useState(() => Math.floor(Date.now() / 60_000) * 60_000);
  useEffect(() => {
    const id = setInterval(() => {
      setNowMinuteMs(Math.floor(Date.now() / 60_000) * 60_000);
    }, 5_000);
    return () => clearInterval(id);
  }, []);

  const calendarLocalizer = buildCalendarLocalizer(weekStartsOn);
  const events = buildEvents(entries, draftEntry, runningEntry, nowMinuteMs, visibleDays);

  const currentView =
    subview === "day" ? Views.DAY : subview === "five-day" ? Views.WORK_WEEK : Views.WEEK;
  const minTime = (() => {
    const date = new Date(calendarDate);
    date.setHours(calendarHours === "business" ? 9 : 0, 0, 0, 0);
    return date;
  })();
  const maxTime = (() => {
    const date = new Date(calendarDate);
    if (calendarHours === "business") {
      date.setHours(17, 0, 0, 0);
    } else {
      date.setHours(23, 59, 59, 999);
    }
    return date;
  })();
  const scrollToTime = (() => {
    const n = new Date();
    n.setMinutes(0, 0, 0);
    n.setHours(Math.max(0, n.getHours() - 1));
    return n;
  })();

  const wrapperRef = useCalendarScroll();

  const [contextMenuState, setContextMenuState] = useState<{
    entry: GithubComTogglTogglApiInternalModelsTimeEntry;
    x: number;
    y: number;
  } | null>(null);

  const handleEventContextMenu = (
    entry: GithubComTogglTogglApiInternalModelsTimeEntry,
    x: number,
    y: number,
  ) => {
    setContextMenuState({ entry, x, y });
  };

  const calendarComponents = {
    event: (props: EventProps<CalendarEvent>) => (
      <CalendarEventCard
        event={props.event}
        onContextMenu={handleEventContextMenu}
        onContinueEntry={onContinueEntry}
        onEditEntry={onEditEntry}
      />
    ),
    header: CalendarDayHeader,
    dayColumnWrapper: CalendarDayColumnWrapper,
  };

  return (
    // No border-top here: `.rbc-time-header` owns the visual separator via its
    // own `border-top` (calendar.css). A second border on this wrapper stacks
    // with the timer bar's `border-bottom` when the page is scrolled to the
    // top (sticky is inactive, day-header is in natural flow), making the
    // seam visually jump from 1px to 2px once the user scrolls back to top.
    <div
      className="bg-[var(--track-surface)]"
      data-scroll-to-now="pending"
      data-testid="timer-calendar-view"
      ref={wrapperRef}
    >
      <CalendarStartEntryContext.Provider value={onStartEntry}>
        <DnDCalendar
          components={calendarComponents}
          date={calendarDate}
          defaultView={Views.WEEK}
          getNow={() => new Date()}
          draggableAccessor={(event) =>
            !event.resource.isLocked && !event.resource.isRunning && !event.resource.isDraft
          }
          endAccessor={(event) => event.end}
          // eslint-disable-next-line @typescript-eslint/no-explicit-any
          dayLayoutAlgorithm={calendarDayLayout as any}
          eventPropGetter={(event) => ({
            className: event.resource.isRunning ? "rbc-event-running" : undefined,
            style: {
              backgroundColor: "transparent",
              border: event.resource.isDraft ? "1px dashed var(--track-accent-outline)" : "none",
              color: "var(--track-text)",
              opacity: event.resource.isDraft ? 0.7 : undefined,
            },
          })}
          events={events}
          formats={{
            timeGutterFormat: (date: Date) => formatClockTime(date, timezone, timeFormat),
          }}
          localizer={calendarLocalizer}
          max={maxTime}
          messages={{
            day: "Day",
            next: "Next",
            previous: "Previous",
            today: "Today",
            week: "Week",
          }}
          min={minTime}
          onDrillDown={(date) => onSelectSubviewDate?.(formatDateIso(date))}
          onEventDrop={({ event, start, end }: EventInteractionArgs<CalendarEvent>) => {
            const nextStart = new Date(start);
            const nextEnd = new Date(end);
            const minutesDelta = Math.round((nextStart.getTime() - event.start.getTime()) / 60_000);
            // A drop is a MOVE: onMoveEntry already shifts both start and
            // stop in a single PUT. Do NOT additionally fire onResizeEntry
            // here — that would issue a second concurrent PUT computed from
            // the stale pre-move snapshot, and last-write-wins would reset
            // `start` back to the original.
            if (minutesDelta !== 0) {
              onMoveEntry?.(event.id, minutesDelta);
            }
            (window as Window & { __calendarDragResult?: unknown }).__calendarDragResult = {
              eventId: event.id,
              minutesDelta,
              start: nextStart.toISOString(),
              end: nextEnd.toISOString(),
            };
          }}
          onEventResize={({ end, event, start }: EventInteractionArgs<CalendarEvent>) => {
            const nextStart = new Date(start);
            const nextEnd = new Date(end);
            const startDelta = Math.round((nextStart.getTime() - event.start.getTime()) / 60_000);
            const endDelta = Math.round((nextEnd.getTime() - event.end.getTime()) / 60_000);
            if (startDelta !== 0) {
              onResizeEntry?.(event.id, "start", startDelta);
            } else if (endDelta !== 0) {
              onResizeEntry?.(event.id, "end", endDelta);
            }
          }}
          onNavigate={() => undefined}
          onSelectEvent={(event, nativeEvent) => {
            const target = nativeEvent.currentTarget;
            if (target instanceof HTMLElement) {
              onEditEntry?.(event.entry, target.getBoundingClientRect());
            }
          }}
          onSelectSlot={(slotInfo: SlotInfo) => {
            if (slotInfo.start && slotInfo.end) {
              onSelectSlot?.({ end: slotInfo.end, start: slotInfo.start });
            }
          }}
          resizable
          resizableAccessor={(event) =>
            !event.resource.isLocked && !event.resource.isRunning && !event.resource.isDraft
          }
          scrollToTime={scrollToTime}
          selectable
          startAccessor={(event) => event.start}
          step={30}
          timeslots={2}
          toolbar={false}
          onView={() => undefined}
          view={currentView}
          views={[Views.WEEK, Views.WORK_WEEK, Views.DAY]}
        />
      </CalendarStartEntryContext.Provider>
      {contextMenuState ? (
        <CalendarEntryContextMenu
          entry={contextMenuState.entry}
          onClose={() => setContextMenuState(null)}
          onCopyDescription={() => {
            onContextMenuAction?.(contextMenuState.entry, "copy-description");
            setContextMenuState(null);
          }}
          onCopyStartLink={() => {
            onContextMenuAction?.(contextMenuState.entry, "copy-start-link");
            setContextMenuState(null);
          }}
          onDelete={() => {
            onContextMenuAction?.(contextMenuState.entry, "delete");
            setContextMenuState(null);
          }}
          onDuplicate={() => {
            onContextMenuAction?.(contextMenuState.entry, "duplicate");
            setContextMenuState(null);
          }}
          onFavorite={
            isEntryFavorited?.(contextMenuState.entry)
              ? undefined
              : () => {
                  onContextMenuAction?.(contextMenuState.entry, "favorite");
                  setContextMenuState(null);
                }
          }
          onSplit={
            contextMenuState.entry.stop
              ? () => {
                  onContextMenuAction?.(contextMenuState.entry, "split");
                  setContextMenuState(null);
                }
              : undefined
          }
          position={{ x: contextMenuState.x, y: contextMenuState.y }}
          projectPath={
            contextMenuState.entry.project_id || contextMenuState.entry.pid
              ? `/projects/${contextMenuState.entry.workspace_id ?? contextMenuState.entry.wid}/list`
              : undefined
          }
        />
      ) : null}
    </div>
  );
}
