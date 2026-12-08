import { describe, expect, it } from "vite-plus/test";

import { parseDurationInput } from "./duration-input.ts";

describe("parseDurationInput", () => {
  it.each([
    ["1.2", 4320],
    ["1,2", 4320],
    ["0.25", 900],
    [".5", 1800],
    ["90", 5400],
    ["1:30", 5400],
    ["1:12:00", 4320],
    ["0:00:45", 45],
    ["1.1h", 3960],
    ["1.1 H", 3960],
    ["2h", 7200],
    ["1h 30m", 5400],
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
    "1:60",
    "1:30:60",
    "-1",
    "1.2.3",
    "30m 1h",
    "h",
    "1000h",
  ])("rejects %j", (input) => {
    expect(parseDurationInput(input)).toBeNull();
  });
});
