import { describe, expect, it } from "vite-plus/test";
import { durationRangeEndingAt, parseDurationInput } from "./duration-input.ts";

describe("durationRangeEndingAt", () => {
  it("ends at the stop minute and starts the duration before it", () => {
    expect(durationRangeEndingAt(new Date("2026-12-07T10:00:45Z"), 1500)).toEqual({
      start: new Date("2026-12-07T09:35:00Z"),
      stop: new Date("2026-12-07T10:00:00Z"),
    });
  });

  it("rounds the duration to whole minutes, at least one", () => {
    const stop = new Date("2026-12-07T10:00:00Z");
    expect(durationRangeEndingAt(stop, 89).start).toEqual(new Date("2026-12-07T09:59:00Z"));
    expect(durationRangeEndingAt(stop, 90).start).toEqual(new Date("2026-12-07T09:58:00Z"));
    expect(durationRangeEndingAt(stop, 10).start).toEqual(new Date("2026-12-07T09:59:00Z"));
  });
});

describe("parseDurationInput", () => {
  it.each([
    ["10m", 600],
    ["10 m", 600],
    ["10min", 600],
    ["10 minutes", 600],
    ["25m", 1500],
    ["1h", 3600],
    ["1 hour", 3600],
    ["2hrs", 7200],
    ["1h30", 5400],
    ["1h30m", 5400],
    ["1h 30m", 5400],
    ["1h25m", 5100],
    ["1h 25 m", 5100],
    ["1.5h", 5400],
    ["1,5h", 5400],
    ["45s", 45],
    ["1m 30s", 90],
    ["1:30", 5400],
    ["1:25", 5100],
    ["0:10:00", 600],
    ["10", 600],
    ["25", 1500],
    ["  25  ", 1500],
    ["1H30M", 5400],
    ["2u", 7200],
    ["1 uur", 3600],
    ["1u 15min", 4500],
    ["90 min", 5400],
  ])("parses %j as %i seconds", (input, expected) => {
    expect(parseDurationInput(input)).toBe(expected);
  });

  it.each([
    "",
    "   ",
    "abc",
    "-10m",
    "-5",
    "1:75",
    "1:30:75",
    "0",
    "0m",
    "10x",
    "m10",
    "30m 1h",
    "1h 1h",
    "10 20",
    "1h30 5",
  ])("rejects %j", (input) => {
    expect(parseDurationInput(input)).toBeNull();
  });
});
