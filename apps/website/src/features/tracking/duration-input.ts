const MAX_DURATION_SECONDS = 999 * 3600;

const NUMBER = String.raw`(\d+(?:\.\d*)?|\.\d+)`;
const UNIT_PATTERN = new RegExp(
  String.raw`^(?:${NUMBER}\s*h(?:ours?|rs?)?)?\s*` +
    String.raw`(?:${NUMBER}\s*m(?:in(?:utes?|s)?)?)?\s*` +
    String.raw`(?:${NUMBER}\s*s(?:ec(?:onds?|s)?)?)?$`,
);
const CLOCK_PATTERN = /^(\d+):(\d{1,2})(?::(\d{1,2}))?$/;
const WHOLE_NUMBER_PATTERN = /^\d+$/;
const DECIMAL_PATTERN = new RegExp(`^${NUMBER}$`);

/**
 * Parses a typed duration the way Toggl's duration field does: whole numbers
 * are minutes, decimals are hours, `h:mm[:ss]` is a clock duration, and
 * `h`/`m`/`s` tokens add up. Returns whole seconds, or null when the input is
 * not a positive duration of at most 999 hours. See docs/issue-fixes/duration-entry.md.
 */
export function parseDurationInput(input: string): number | null {
  const text = input.trim().toLowerCase().replaceAll(",", ".");
  if (!text) return null;
  return acceptDuration(readSeconds(text));
}

function readSeconds(text: string): number | null {
  if (WHOLE_NUMBER_PATTERN.test(text)) return Number(text) * 60;
  if (DECIMAL_PATTERN.test(text)) return Number(text) * 3600;

  const clock = CLOCK_PATTERN.exec(text);
  if (clock) {
    const [, hours, minutes, seconds = "0"] = clock;
    if (Number(minutes) >= 60 || Number(seconds) >= 60) return null;
    return Number(hours) * 3600 + Number(minutes) * 60 + Number(seconds);
  }

  const units = UNIT_PATTERN.exec(text);
  if (units && (units[1] ?? units[2] ?? units[3]) !== undefined) {
    const [, hours = "0", minutes = "0", seconds = "0"] = units;
    return Number(hours) * 3600 + Number(minutes) * 60 + Number(seconds);
  }
  return null;
}

function acceptDuration(seconds: number | null): number | null {
  if (seconds === null || !Number.isFinite(seconds)) return null;
  const rounded = Math.round(seconds);
  return rounded > 0 && rounded <= MAX_DURATION_SECONDS ? rounded : null;
}
