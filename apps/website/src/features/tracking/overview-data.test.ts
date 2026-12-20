import { describe, expect, it } from "vite-plus/test";

import type { GithubComTogglTogglApiInternalModelsTimeEntry } from "../../shared/api/generated/public-track/types.gen.ts";
import { splitAtMidnight } from "./calendar-types.ts";
import { buildEvents } from "./calendar-events-builder.ts";
import {
  buildEntryGroups,
  collapseSimilarEntries,
  formatEntryRange,
  resolveEntryDurationSeconds,
} from "./overview-data.ts";

/**
 * Entry 2371 shape from toggl CLI: start 2026-04-13 22:48:22 local,
 * stop exactly 2026-04-14 00:00:00 local. Such an entry must group under
 * its START date (2026-04-13), and its time-range label must render the
 * end as "00:00" — NOT collapse to the next day or display "running".
 */
describe("time entry ending exactly at next-day midnight", () => {
  const timezone = "UTC";

  const entry: GithubComTogglTogglApiInternalModelsTimeEntry = {
    id: 2371,
    description: "tob的本质",
    start: "2026-04-13T22:48:22Z",
    stop: "2026-04-14T00:00:00Z",
    duration: 4298,
    billable: false,
    workspace_id: 1,
    tags: [],
    project_id: null,
  };

  it("groups under the start date, not the stop date", () => {
    const groups = buildEntryGroups([entry], timezone);
    expect(groups).toHaveLength(1);
    expect(groups[0].key).toBe("2026-04-13");
    expect(groups[0].entries).toHaveLength(1);
    expect(groups[0].entries[0].id).toBe(2371);
  });

  it("formatEntryRange shows '22:48 – 00:00' in 24-hour format", () => {
    const range = formatEntryRange(entry, timezone, "HH:mm");
    expect(range).toBe("22:48 \u2013 00:00");
  });

  /**
   * Regression: an entry ending exactly at next-day 00:00 must NOT produce a
   * segment that straddles the day boundary. react-big-calendar promotes any
   * event whose `end` lands on a different calendar day into the all-day row
   * (or drops it from the time grid entirely), which is why entry 2371
   * disappeared from the calendar. splitAtMidnight must clip the tail to
   * `midnight - 1ms` so the segment stays in the start day's time grid —
   * the same clipping the cross-day (else) branch already applies.
   */
  it("splitAtMidnight keeps an entry ending exactly at next-day midnight in the start day", () => {
    const start = new Date(2026, 3, 13, 22, 48, 22); // local 2026-04-13 22:48:22
    const end = new Date(2026, 3, 14, 0, 0, 0, 0); // local 2026-04-14 00:00:00.000

    const segments = splitAtMidnight(start, end, [start, end]);

    expect(segments).toHaveLength(1);
    // The segment must end on the SAME calendar day it started, otherwise
    // react-big-calendar renders it as an all-day event.
    expect(segments[0].start.getDate()).toBe(13);
    expect(segments[0].end.getDate()).toBe(13);
    // Tail clipped to 23:59:59.999 of the start day (midnight - 1 ms).
    expect(segments[0].end.getTime()).toBe(end.getTime() - 1);
  });
});

describe("calendar event dates", () => {
  it("renders a completed duration-only entry at its recorded start and duration", () => {
    const start = new Date(2026, 3, 13, 9);
    const end = new Date(2026, 3, 13, 9, 30);
    const entries = [{ id: 1, start: start.toISOString(), duration: 1800 }];
    const events = buildEvents(entries, undefined, undefined, end.getTime(), [start]);
    expect(events.map(({ start, end, resource }) => [start, end, resource.isRunning])).toEqual([
      [start, end, false],
    ]);
  });

  it("only lays out the visible day of a cross-midnight entry", () => {
    const start = new Date(2026, 3, 13, 23);
    const end = new Date(2026, 3, 14, 1);
    const entries = [{ id: 1, start: start.toISOString(), stop: end.toISOString() }];
    const events = buildEvents(entries, undefined, undefined, end.getTime(), [end]);

    expect(events.map(({ start, end }) => [start, end])).toEqual([[new Date(2026, 3, 14), end]]);
  });

  it("keeps a zero-second completed entry visible and skips unusable end times", () => {
    const start = new Date(2026, 3, 13, 9);
    const base = { start: start.toISOString() };
    const entries = [
      { ...base, id: 1, duration: 0 },
      { ...base, id: 2, stop: new Date(2026, 3, 13, 8).toISOString() },
      { ...base, id: 3, stop: "invalid" },
      { ...base, id: 4 },
    ];
    const events = buildEvents(entries, undefined, undefined, start.getTime(), [start]);
    expect(events.map(({ id, end }) => [id, end])).toEqual([[1, new Date(2026, 3, 13, 9, 1)]]);
  });

  it("shows the visible portion of an ongoing timer", () => {
    const now = new Date(2026, 3, 13, 10);
    const running = { id: 1, start: new Date(2026, 3, 12, 18).toISOString(), duration: -1 };
    const events = buildEvents([], undefined, running, now.getTime(), [now]);
    expect(events.map(({ start, end, resource }) => [start, end, resource.isRunning])).toEqual([
      [new Date(2026, 3, 13), now, true],
    ]);
  });
});

describe("collapseSimilarEntries", () => {
  it("sums durations across all grouped entries even when each entry has start and stop", () => {
    const entries: GithubComTogglTogglApiInternalModelsTimeEntry[] = [
      {
        id: 2,
        description: "test",
        start: "2026-12-17T07:55:00Z",
        stop: "2026-12-17T07:55:04Z",
        duration: 4,
        workspace_id: 1,
      },
      {
        id: 1,
        description: "test",
        start: "2026-12-17T07:50:00Z",
        stop: "2026-12-17T07:50:01Z",
        duration: 1,
        workspace_id: 1,
      },
    ];

    const groups = buildEntryGroups(entries, "UTC");
    const collapsed = collapseSimilarEntries(groups);

    expect(collapsed).toHaveLength(1);
    expect(collapsed[0].entries).toHaveLength(1);
    expect(collapsed[0].entries[0]._groupCount).toBe(2);
    expect(resolveEntryDurationSeconds(collapsed[0].entries[0])).toBe(5);
    expect(collapsed[0].totalSeconds).toBe(5);
    expect(
      collapsed[0].entries[0]._groupEntries?.map((entry) => resolveEntryDurationSeconds(entry)),
    ).toEqual([4, 1]);
  });
});
