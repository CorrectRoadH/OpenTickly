import { traceOperation } from "@opentickly/monitoring/operations";
import { type DurationFormat, formatClockDuration } from "../../features/tracking/overview-data.ts";
import type { ReportDetailedEntry } from "../../shared/query/report-detailed-entries.ts";
import type { ReportsBreakdownRow } from "./reports-page-data.ts";

/**
 * Generates a CSV string from breakdown rows and triggers a download.
 * Columns: Project/Group, Client, Duration, Amount.
 * Includes a total row at the bottom.
 */
export function exportReportCsv(breakdownRows: ReportsBreakdownRow[], totalDuration: string): void {
  return traceOperation("report.export", () => {
    const header = "Project,Client,Duration,Amount";
    const dataRows = breakdownRows.map((row) => {
      const name = escapeCsvField(row.name);
      const client = escapeCsvField(row.clientName ?? "");
      const duration = escapeCsvField(row.duration);
      return `${name},${client},${duration},`;
    });
    const totalRow = `Total,,${escapeCsvField(totalDuration)},`;
    downloadCsv([header, ...dataRows, totalRow].join("\n"));
  });
}

/** Builds the Detailed report CSV: one line per time entry, labelled with its member. */
export function buildDetailedReportCsv(
  rows: ReportDetailedEntry[],
  durationFormat: DurationFormat,
): string {
  const header = "User,Description,Project,Client,Start,Stop,Duration,Tags,Billable";
  const lines = rows.map((row) =>
    [
      row.userName,
      row.description,
      row.projectName,
      row.clientName,
      row.start,
      row.stop ?? "",
      formatClockDuration(row.seconds, durationFormat),
      row.tagNames.join(", "),
      row.billable ? "Yes" : "No",
    ]
      .map(escapeCsvField)
      .join(","),
  );
  return [header, ...lines].join("\n");
}

export function exportDetailedReportCsv(
  rows: ReportDetailedEntry[],
  durationFormat: DurationFormat,
): void {
  return traceOperation("report.export", () => {
    downloadCsv(buildDetailedReportCsv(rows, durationFormat));
  });
}

function downloadCsv(csv: string): void {
  const blob = new Blob([csv], { type: "text/csv;charset=utf-8;" });
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement("a");
  anchor.href = url;
  anchor.download = `report-${new Date().toISOString().slice(0, 10)}.csv`;
  document.body.appendChild(anchor);
  anchor.click();
  document.body.removeChild(anchor);
  URL.revokeObjectURL(url);
}

function escapeCsvField(value: string): string {
  if (value.includes(",") || value.includes('"') || value.includes("\n")) {
    return `"${value.replace(/"/g, '""')}"`;
  }
  return value;
}
