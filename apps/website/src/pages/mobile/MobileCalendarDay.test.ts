import { expect, it, vi } from "vite-plus/test";
import { calendarDay, calendarSegments, shiftEntry } from "./MobileCalendarDay.ts";
vi.mock("../../app/i18n.ts", () => ({ default: { language: "en" } }));

it.each([
  ["2026-03-08", 23],
  ["2026-11-01", 25],
] as const)("clips the entire intervening %s to its actual elapsed hours", (key, hours) => {
  const day = calendarDay(key, "America/New_York");
  const source = { start: "2026-01-01T00:00Z", stop: "2026-12-01T00:00Z" };
  const segments = calendarSegments(
    [
      source,
      { start: source.start, stop: new Date(day.start).toISOString() },
      { start: new Date(day.end).toISOString(), stop: source.stop },
    ],
    day,
    Date.now(),
  );
  expect(segments).toMatchObject([
    { entry: source, top: 0, height: hours * 60, seconds: hours * 3600 },
  ]);
});
it("clips running entries from earlier days and ignores invalid times", () => {
  const day = calendarDay("2026-12-16", "Asia/Kathmandu");
  expect(
    calendarSegments(
      [
        { start: "2026-12-12T12:00Z", duration: -1 },
        { start: "bad", stop: "bad" },
      ],
      day,
      Date.parse("2026-12-15T19:00Z"),
    ),
  ).toMatchObject([{ top: 0, height: 45, seconds: 2700 }]);
});
it("preserves elapsed time across a clock change and never shifts a running timer", () => {
  const entry = { start: "2026-03-08T06:45:05Z", stop: "2026-03-08T07:45:05Z" };
  expect(shiftEntry(entry, 30)).toEqual({
    start: "2026-03-08T07:15:05.000Z",
    stop: "2026-03-08T08:15:05.000Z",
  });
  expect(shiftEntry({ start: entry.start, duration: -1 }, 30)).toBeNull();
});
