const DATE_PATTERN = /^\d{4}-\d{2}-\d{2}$/;

export type TimerSearch = {
  date?: unknown;
  /** OpenTickly start-link params */
  description?: unknown;
  task_id?: unknown;
  project_id?: unknown;
  tag_ids?: unknown;
  billable?: unknown;
  /** Toggl-compatible aliases */
  desc?: unknown;
  wid?: unknown;
};

export type ParsedTimerSearch = {
  date?: string;
  /** Start-link params: when present, auto-start a timer */
  start?: {
    description?: string;
    taskId?: number;
    projectId?: number;
    tagIds?: number[];
    billable?: boolean;
  };
};

/**
 * Parses the ?date=YYYY-MM-DD search param and optional start-link params
 * for the /timer route. Supports both OpenTickly params (description, project_id,
 * task_id, tag_ids, billable) and Toggl-compatible aliases (desc, wid).
 */
export function parseTimerSearch(search: TimerSearch | undefined): ParsedTimerSearch {
  const result: ParsedTimerSearch = {};

  // Parse date
  const rawDate = search?.date;
  if (typeof rawDate === "string" && DATE_PATTERN.test(rawDate)) {
    const parsed = new Date(rawDate + "T00:00:00");
    if (!Number.isNaN(parsed.getTime())) {
      result.date = rawDate;
    }
  }

  // Parse start-link params (any present param triggers start)
  const rawDesc =
    typeof search?.description === "string"
      ? search.description
      : typeof search?.desc === "string"
        ? search.desc
        : undefined;
  const rawProjectId = parsePositiveInt(search?.project_id);
  const taskId = parsePositiveInt(search?.task_id);
  const rawTagIds = parseIntList(search?.tag_ids);
  const rawBillable = search?.billable === "true" || search?.billable === true;

  const hasStartParams =
    rawDesc != null || rawProjectId != null || rawTagIds != null || rawBillable;

  if (hasStartParams) {
    result.start = {};
    if (rawDesc != null) result.start.description = rawDesc;
    if (rawProjectId != null) result.start.projectId = rawProjectId;
    if (rawProjectId && taskId) result.start.taskId = taskId;
    if (rawTagIds != null) result.start.tagIds = rawTagIds;
    if (rawBillable) result.start.billable = true;
  }

  return result;
}

/**
 * Converts a validated YYYY-MM-DD string into a local-midnight Date,
 * or returns undefined if the string is absent/invalid.
 */
export function resolveTimerSearchDate(date: string | undefined): Date | undefined {
  if (date == null) {
    return undefined;
  }
  const parsed = new Date(date + "T00:00:00");
  return Number.isNaN(parsed.getTime()) ? undefined : parsed;
}

function parsePositiveInt(value: unknown): number | undefined {
  if (value == null) return undefined;
  const n = Number(value);
  return Number.isFinite(n) && n > 0 && Number.isInteger(n) ? n : undefined;
}

function parseIntList(value: unknown): number[] | undefined {
  if (value == null) return undefined;
  const raw =
    typeof value === "string" || typeof value === "number" || typeof value === "bigint"
      ? String(value)
      : undefined;
  if (!raw?.trim()) return undefined;
  const nums = raw
    .split(",")
    .map(Number)
    .filter((n) => Number.isFinite(n) && Number.isInteger(n) && n > 0);
  return nums.length > 0 ? nums : undefined;
}

export type StartParams = NonNullable<ParsedTimerSearch["start"]>;

export function buildTimerStartLink({
  description,
  projectId,
  taskId,
  tagIds,
  billable,
}: {
  description?: string | null;
  projectId?: number | null;
  taskId?: number | null;
  tagIds?: number[] | null;
  billable?: boolean | null;
}) {
  const url = new URL("/timer", window.location.origin);
  if (description?.trim()) url.searchParams.set("description", description.trim());
  if (projectId) url.searchParams.set("project_id", String(projectId));
  if (projectId && taskId) url.searchParams.set("task_id", String(taskId));
  if (tagIds?.length) url.searchParams.set("tag_ids", tagIds.join(","));
  if (billable) url.searchParams.set("billable", "true");
  return url.href;
}

// Read the query verbatim so descriptions such as 234 and true stay strings.
export function readTimerSearch(search: string) {
  return parseTimerSearch(Object.fromEntries(new URLSearchParams(search)));
}
