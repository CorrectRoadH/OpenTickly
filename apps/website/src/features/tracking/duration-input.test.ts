import { describe, expect, it } from "vite-plus/test";

import {
  durationRangeEndingAt,
  durationRangeStartingAt,
  parseDurationInput,
} from "./duration-input.ts";

describe("parseDurationInput", () => {
  it.each([
    ["1.2", 4320],
    ["1,2", 4320],
    ["0.25", 900],
    [".5", 1800],
    ["25", 1500],
    ["90", 5400],
    ["1:30", 5400],
    ["1:12:00", 4320],
    ["0:00:45", 45],
    ["1.1h", 3960],
    ["1.1 H", 3960],
    ["2h", 7200],
    ["1h30", 5400],
    ["1h 30", 5400],
    ["2 hrs 15", 8100],
    ["1h 30m", 5400],
    ["1h30s", 3630],
    ["1h30m15s", 5415],
    ["45m", 2700],
    ["45 min", 2700],
    ["90s", 90],
    ["1.5 hours", 5400],
    ["  2 hrs ", 7200],
  ])("reads %s as %i seconds", (input, seconds) => {
    expect(parseDurationInput(input)).toBe(seconds);
  });

  it.each([
    "",
    "abc",
    "0",
    "0.0",
    "0:00",
    "0h 0",
    "1:60",
    "1:30:60",
    "-1",
    "1.2.3",
    "30m 1h",
    "30m 15",
    "1h 30 15",
    "h",
    "1000h",
    "999h 1",
  ])("rejects %j", (input) => {
    expect(parseDurationInput(input)).toBeNull();
  });
});

describe("manual duration range helpers", () => {
  it("builds minute-precision ranges ending at stop or starting at start", () => {
    expect(durationRangeEndingAt(new Date("2026-12-07T10:00:45Z"), 1500)).toEqual({
      start: new Date("2026-12-07T09:35:00Z"),
      stop: new Date("2026-12-07T10:00:00Z"),
    });
    expect(durationRangeStartingAt(new Date("2026-12-07T09:00:30Z"), 4320)).toEqual({
      start: new Date("2026-12-07T09:00:00Z"),
      stop: new Date("2026-12-07T10:12:00Z"),
    });
    expect(durationRangeStartingAt(new Date("2026-12-07T09:00:00Z"), 10)).toEqual({
      start: new Date("2026-12-07T09:00:00Z"),
      stop: new Date("2026-12-07T09:01:00Z"),
    });
  });
});
