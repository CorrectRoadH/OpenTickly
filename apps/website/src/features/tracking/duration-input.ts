/**
 * Parses a typed duration such as `25`, `10m`, `1h30`, `1h 25 m`, `1.5h`,
 * `1:25` or `0:10:00` into whole seconds. Returns `null` when the input is not
 * a positive duration.
 *
 * - A bare number means minutes (`25` = 25 minutes).
 * - `h:mm` and `h:mm:ss` are clock-style durations.
 * - Unit parts go from large to small, each at most once. A bare number right
 *   after an hour part means minutes (`1h30`).
 * - English and Dutch unit words are accepted (`h`, `hour`, `u`, `uur`,
 *   `m`, `min`, `minuten`, `s`, `sec`), case-insensitive. A comma works as the
 *   decimal separator (`1,5h`).
 *
 * The timesheet grid keeps its own rule (bare number = hours); this parser is
 * for the manual entry bar and the time entry editor.
 */
export function parseDurationInput(value: string): number | null {
  const normalized = value.trim().toLowerCase().replace(/,/g, ".");
  if (!normalized) return null;

  const seconds =
    parseClockDuration(normalized) ?? parseBareMinutes(normalized) ?? parseUnitParts(normalized);
  if (seconds == null) return null;

  const rounded = Math.round(seconds);
  return rounded > 0 ? rounded : null;
}

/**
 * Builds a minute-precision range of `seconds` that ends at `stop`, for the
 * manual entry bar whose time fields have no seconds. The stop is truncated
 * to the minute and the duration rounded to whole minutes (at least one).
 */
export function durationRangeEndingAt(stop: Date, seconds: number): { start: Date; stop: Date } {
  const stopMs = Math.floor(stop.getTime() / 60_000) * 60_000;
  const durationMs = Math.max(1, Math.round(seconds / 60)) * 60_000;
  return { start: new Date(stopMs - durationMs), stop: new Date(stopMs) };
}

const HOUR = 0;
const MINUTE = 1;
const SECOND = 2;
const RANK_SECONDS = [3600, 60, 1];

const UNIT_RANKS: Record<string, number> = {
  h: HOUR,
  hr: HOUR,
  hrs: HOUR,
  hour: HOUR,
  hours: HOUR,
  u: HOUR,
  uur: HOUR,
  uren: HOUR,
  m: MINUTE,
  min: MINUTE,
  mins: MINUTE,
  minute: MINUTE,
  minutes: MINUTE,
  minuut: MINUTE,
  minuten: MINUTE,
  s: SECOND,
  sec: SECOND,
  secs: SECOND,
  second: SECOND,
  seconds: SECOND,
  seconde: SECOND,
  seconden: SECOND,
};

function parseClockDuration(value: string): number | null {
  const match = /^(\d+):([0-5]?\d)(?::([0-5]?\d))?$/.exec(value);
  if (!match) return null;
  return Number(match[1]) * 3600 + Number(match[2]) * 60 + Number(match[3] ?? 0);
}

function parseBareMinutes(value: string): number | null {
  return /^\d+(?:\.\d+)?$/.test(value) ? Number(value) * 60 : null;
}

function parseUnitParts(value: string): number | null {
  const part = /(\d+(?:\.\d+)?)\s*([a-z]*)\s*/y;
  let index = 0;
  let total = 0;
  let previousRank = -1;

  while (index < value.length) {
    part.lastIndex = index;
    const match = part.exec(value);
    if (!match) return null;
    index = part.lastIndex;

    const isTrailingMinutes = match[2] === "" && previousRank === HOUR && index === value.length;
    const rank = isTrailingMinutes ? MINUTE : UNIT_RANKS[match[2]];
    if (rank === undefined || rank <= previousRank) return null;

    previousRank = rank;
    total += Number(match[1]) * RANK_SECONDS[rank];
  }

  return total;
}
