import {
  type ReportDetailedEntry,
  useReportDetailedEntries,
} from "../../shared/query/report-detailed-entries.ts";
import type { WeeklyReportQueryOptions } from "../../shared/query/web-shell.ts";

export type DetailedReportParams = {
  workspaceId: number;
  query: WeeklyReportQueryOptions;
  clientFilter: string[];
  memberFilter: string[];
};

/*
 * Project, tag and description filters are applied by the reports endpoint.
 * Member and client filters are name-based in the reports page state, so they
 * are applied here against the names the endpoint returns. Running entries
 * (negative duration) are left out.
 */
export function filterDetailedRows(
  entries: ReportDetailedEntry[],
  clientFilter: string[],
  memberFilter: string[],
): ReportDetailedEntry[] {
  return entries
    .filter((entry) => entry.durationSeconds >= 0)
    .filter((entry) => memberFilter.length === 0 || memberFilter.includes(entry.userName.trim()))
    .filter((entry) => clientFilter.length === 0 || clientFilter.includes(entry.clientName.trim()))
    .sort((a, b) => b.start.localeCompare(a.start));
}

/**
 * The rows the Detailed tab shows, shared by the table and its CSV export so
 * both always contain the same entries.
 */
export function useDetailedReportRows(params: DetailedReportParams, enabled = true) {
  const query = useReportDetailedEntries(params.workspaceId, params.query, enabled);
  const rows = query.data
    ? filterDetailedRows(query.data, params.clientFilter, params.memberFilter)
    : [];
  return { query, rows };
}
