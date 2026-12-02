import { type ReactElement } from "react";
import { useTranslation } from "react-i18next";

import { formatClockDuration } from "../../features/tracking/overview-data.ts";
import { formatTimeHHMM } from "../../shared/lib/time-format.ts";
import {
  type ReportDetailedEntry,
  useReportDetailedEntries,
} from "../../shared/query/report-detailed-entries.ts";
import { useUserPreferences } from "../../shared/query/useUserPreferences.ts";
import { ReportsSurfaceMessage } from "./ReportsSharedWidgets.tsx";

type ReportsDetailedViewProps = {
  rounding: number;
  roundingMinutes: number;
  workspaceId: number;
  dateRange: {
    endDate: string;
    startDate: string;
  };
  filters: {
    description?: string;
    projectIds?: number[];
    tagIds?: number[];
  };
  clientFilter: string[];
  memberFilter: string[];
};

/*
 * Project, tag and description filters are applied by the reports endpoint.
 * Member and client filters are name-based in the reports page state, so they
 * are applied here against the names the endpoint returns.
 */
function matchesNameFilters(
  entry: ReportDetailedEntry,
  clientFilter: string[],
  memberFilter: string[],
): boolean {
  if (memberFilter.length > 0 && !memberFilter.includes(entry.userName.trim())) {
    return false;
  }
  if (clientFilter.length > 0 && !clientFilter.includes(entry.clientName.trim())) {
    return false;
  }
  return true;
}

function formatDate(isoString: string): string {
  const date = new Date(isoString);
  if (Number.isNaN(date.getTime())) return "-";
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, "0")}-${String(date.getDate()).padStart(2, "0")}`;
}

export function ReportsDetailedView({
  rounding,
  roundingMinutes,
  clientFilter,
  dateRange,
  filters,
  memberFilter,
  workspaceId,
}: ReportsDetailedViewProps): ReactElement {
  const { t } = useTranslation("reports");
  const { durationFormat } = useUserPreferences();
  const entriesQuery = useReportDetailedEntries(workspaceId, {
    ...dateRange,
    ...filters,
    rounding,
    roundingMinutes,
  });

  if (entriesQuery.isPending) {
    return <ReportsSurfaceMessage message={t("loadingDetailedEntries")} />;
  }

  if (entriesQuery.isError) {
    return <ReportsSurfaceMessage message={t("couldNotLoadTimeEntries")} tone="error" />;
  }

  const filteredEntries = entriesQuery.data
    .filter((entry) => entry.durationSeconds >= 0)
    .filter((entry) => matchesNameFilters(entry, clientFilter, memberFilter))
    .sort((a, b) => b.start.localeCompare(a.start));

  if (filteredEntries.length === 0) {
    return <ReportsSurfaceMessage message={t("noTimeEntriesFound")} />;
  }

  const totalSeconds = filteredEntries.reduce((sum, entry) => sum + entry.durationSeconds, 0);

  return (
    <section
      className="mt-5 overflow-hidden rounded-[8px] border border-[var(--track-border)] bg-[var(--track-surface)]"
      data-testid="reports-detailed-table"
    >
      <div className="overflow-x-auto">
        <table className="w-full text-left text-[12px]">
          <thead>
            <tr className="border-b border-[var(--track-border)] text-[11px] font-semibold uppercase tracking-[0.04em] text-[var(--track-text-muted)]">
              <th className="px-4 py-3">{t("description")}</th>
              <th className="px-4 py-3">{t("member")}</th>
              <th className="px-4 py-3">{t("project")}</th>
              <th className="px-4 py-3">{t("client")}</th>
              <th className="px-4 py-3 text-right">{t("duration")}</th>
              <th className="px-4 py-3">{t("startTime")}</th>
              <th className="px-4 py-3">{t("stopTime")}</th>
              <th className="px-4 py-3">{t("tags")}</th>
              <th className="px-4 py-3 text-center">{t("billable")}</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[var(--track-border)]">
            {filteredEntries.map((entry) => (
              <DetailedRow entry={entry} key={entry.id} />
            ))}
          </tbody>
          <tfoot>
            <tr className="border-t border-[var(--track-border)] bg-[var(--track-surface-muted)]">
              <td className="px-4 py-3 text-[12px] font-semibold text-white" colSpan={4}>
                {t("totalEntries", { count: filteredEntries.length })}
              </td>
              <td className="px-4 py-3 text-right text-[12px] font-semibold tabular-nums text-white">
                {formatClockDuration(totalSeconds, durationFormat)}
              </td>
              <td colSpan={4} />
            </tr>
          </tfoot>
        </table>
      </div>
    </section>
  );
}

function DetailedRow({ entry }: { entry: ReportDetailedEntry }): ReactElement {
  const { t } = useTranslation("reports");
  const { durationFormat } = useUserPreferences();

  return (
    <tr className="text-[12px] text-white hover:bg-[var(--track-surface-muted)]">
      <td className="max-w-[240px] truncate px-4 py-3">
        {entry.description.trim() || (
          <span className="text-[var(--track-text-soft)]">{t("noDescription")}</span>
        )}
      </td>
      <td className="px-4 py-3 text-[var(--track-text-muted)]">
        {entry.userName.trim() || "-"}
      </td>
      <td className="px-4 py-3 text-[var(--track-text-muted)]">
        {entry.projectName.trim() || "-"}
      </td>
      <td className="px-4 py-3 text-[var(--track-text-muted)]">
        {entry.clientName.trim() || "-"}
      </td>
      <td className="px-4 py-3 text-right tabular-nums">
        {formatClockDuration(entry.durationSeconds, durationFormat)}
      </td>
      <td className="whitespace-nowrap px-4 py-3 tabular-nums text-[var(--track-text-muted)]">
        {formatDate(entry.start)} {formatTimeHHMM(entry.start)}
      </td>
      <td className="px-4 py-3 tabular-nums text-[var(--track-text-muted)]">
        {formatTimeHHMM(entry.stop)}
      </td>
      <td className="max-w-[180px] truncate px-4 py-3 text-[var(--track-text-muted)]">
        {entry.tagNames.length > 0 ? entry.tagNames.join(", ") : "-"}
      </td>
      <td className="px-4 py-3 text-center text-[var(--track-text-muted)]">
        {entry.billable ? "$" : "-"}
      </td>
    </tr>
  );
}
