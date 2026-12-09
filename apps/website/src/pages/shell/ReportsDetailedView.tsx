import { type ReactElement } from "react";
import { useTranslation } from "react-i18next";

import { formatClockDuration } from "../../features/tracking/overview-data.ts";
import { formatTimeHHMM } from "../../shared/lib/time-format.ts";
import type { ReportDetailedEntry } from "../../shared/query/report-detailed-entries.ts";
import { useUserPreferences } from "../../shared/query/useUserPreferences.ts";
import { ReportsSurfaceMessage } from "./ReportsSharedWidgets.tsx";

type ReportsDetailedViewProps = {
  isError: boolean;
  isPending: boolean;
  rows: ReportDetailedEntry[];
};

function formatDate(isoString: string): string {
  const date = new Date(isoString);
  if (Number.isNaN(date.getTime())) return "-";
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, "0")}-${String(date.getDate()).padStart(2, "0")}`;
}

export function ReportsDetailedView({
  isError,
  isPending,
  rows,
}: ReportsDetailedViewProps): ReactElement {
  const { t } = useTranslation("reports");
  const { durationFormat } = useUserPreferences();
  const totalSeconds = rows.reduce((sum, entry) => sum + entry.seconds, 0);

  if (isPending) {
    return <ReportsSurfaceMessage message={t("loadingDetailedEntries")} />;
  }

  if (isError) {
    return <ReportsSurfaceMessage message={t("couldNotLoadTimeEntries")} tone="error" />;
  }

  if (rows.length === 0) {
    return <ReportsSurfaceMessage message={t("noTimeEntriesFound")} />;
  }

  return (
    <section
      className="mt-5 overflow-hidden rounded-[8px] border border-[var(--track-border)] bg-[var(--track-surface)]"
      data-testid="reports-detailed-table"
    >
      <div className="overflow-x-auto">
        <table className="w-full text-left text-[12px]">
          <thead>
            <tr className="border-b border-[var(--track-border)] text-[11px] font-semibold uppercase tracking-[0.04em] text-[var(--track-text-muted)]">
              <th className="px-4 py-3">{t("member")}</th>
              <th className="px-4 py-3">{t("description")}</th>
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
            {rows.map((entry) => (
              <DetailedRow entry={entry} key={entry.id} />
            ))}
          </tbody>
          <tfoot>
            <tr className="border-t border-[var(--track-border)] bg-[var(--track-surface-muted)]">
              <td className="px-4 py-3 text-[12px] font-semibold text-white" colSpan={4}>
                {t("totalEntries", { count: rows.length })}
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
  const tags = entry.tagNames;

  return (
    <tr
      className="text-[12px] text-white hover:bg-[var(--track-surface-muted)]"
      data-testid="reports-detailed-row"
    >
      <td className="px-4 py-3 text-[var(--track-text-muted)]">{entry.userName}</td>
      <td className="max-w-[240px] truncate px-4 py-3">
        {entry.description?.trim() || (
          <span className="text-[var(--track-text-soft)]">{t("noDescription")}</span>
        )}
      </td>
      <td className="px-4 py-3 text-[var(--track-text-muted)]">
        {entry.projectName.trim() || "-"}
      </td>
      <td className="px-4 py-3 text-[var(--track-text-muted)]">{entry.clientName.trim() || "-"}</td>
      <td className="px-4 py-3 text-right tabular-nums">
        {formatClockDuration(entry.seconds, durationFormat)}
      </td>
      <td className="whitespace-nowrap px-4 py-3 tabular-nums text-[var(--track-text-muted)]">
        {formatDate(entry.start)} {formatTimeHHMM(entry.start)}
      </td>
      <td className="px-4 py-3 tabular-nums text-[var(--track-text-muted)]">
        {formatTimeHHMM(entry.stop)}
      </td>
      <td className="max-w-[180px] truncate px-4 py-3 text-[var(--track-text-muted)]">
        {tags.length > 0 ? tags.join(", ") : "-"}
      </td>
      <td className="px-4 py-3 text-center text-[var(--track-text-muted)]">
        {entry.billable ? "$" : "-"}
      </td>
    </tr>
  );
}
