import { describe, expect, it } from "vite-plus/test";

import { buildMonthWeeks, weekdayLabels } from "./week-range.ts";

const NAMES = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];

describe("weekdayLabels", () => {
  it.each([0, 1, 6])("matches the grid columns when the week starts on day %i", (weekStartsOn) => {
    const labels = weekdayLabels(weekStartsOn);
    const firstWeek = buildMonthWeeks(new Date(2026, 11, 1), weekStartsOn)[0];

    expect(firstWeek.map((day) => NAMES[day.getDay()])).toEqual(labels);
  });

  it("puts 1 December 2026 under Tue when the week starts on Sunday", () => {
    const labels = weekdayLabels(0);
    const firstWeek = buildMonthWeeks(new Date(2026, 11, 1), 0)[0];
    const column = firstWeek.findIndex((day) => day.getDate() === 1 && day.getMonth() === 11);

    expect(labels[column]).toBe("Tue");
  });
});
