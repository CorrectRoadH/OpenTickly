import type { ReportDetailedEntry } from "../../shared/query/report-detailed-entries.ts";

/**
 * Applies the name-based member/client filters the Summary report uses and
 * orders rows newest first.
 */
export function selectDetailedRows(
  entries: ReportDetailedEntry[],
  memberFilter: string[],
  clientFilter: string[],
): ReportDetailedEntry[] {
  const members = new Set(memberFilter);
  const clients = new Set(clientFilter);
  return entries
    .filter((entry) => members.size === 0 || members.has(entry.userName.trim()))
    .filter((entry) => clients.size === 0 || clients.has(entry.clientName.trim()))
    .toSorted((a, b) => b.start.localeCompare(a.start));
}
