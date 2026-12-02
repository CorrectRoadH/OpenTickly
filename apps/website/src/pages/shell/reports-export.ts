import { traceOperation } from "@opentickly/monitoring/operations";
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
    downloadCsv([header, ...dataRows, totalRow].join("\n"), "report");
  });
}

const DETAILED_HEADER = [
  "User",
  "Client",
  "Project",
  "Description",
  "Billable",
  "Start date",
  "Start time",
  "End date",
  "End time",
  "Duration",
  "Duration (decimal hours)",
  "Tags",
];

/**
 * Builds the Detailed report CSV: one line per time entry, with the same
 * columns as Toggl Track's detailed export (minus email, task and amount).
 * Dates and times are in the browser's local time zone.
 */
export function buildDetailedReportCsv(rows: ReportDetailedEntry[]): string {
  const lines = rows.map((row) =>
    [
      row.userName,
      row.clientName,
      row.projectName,
      row.description,
      row.billable ? "Yes" : "No",
      localDate(row.start),
      localTime(row.start),
      localDate(row.stop),
      localTime(row.stop),
      formatHms(row.durationSeconds),
      (row.durationSeconds / 3600).toFixed(2),
      row.tagNames.join(", "),
    ]
      .map((field) => escapeCsvField(field.trim()))
      .join(","),
  );
  return [DETAILED_HEADER.join(","), ...lines].join("\n");
}

export function exportDetailedReportCsv(rows: ReportDetailedEntry[]): void {
  return traceOperation("report.export", () => {
    downloadCsv(buildDetailedReportCsv(rows), "detailed-report");
  });
}

/*
 * The BOM makes Excel read the file as UTF-8, so accented names survive.
 */
function downloadCsv(csv: string, prefix: string): void {
  const blob = new Blob(["\uFEFF", csv], { type: "text/csv;charset=utf-8;" });
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement("a");
  anchor.href = url;
  anchor.download = `${prefix}-${new Date().toISOString().slice(0, 10)}.csv`;
  document.body.appendChild(anchor);
  anchor.click();
  document.body.removeChild(anchor);
  URL.revokeObjectURL(url);
}

function parseDate(isoString: string | undefined): Date | null {
  if (!isoString) return null;
  const date = new Date(isoString);
  return Number.isNaN(date.getTime()) ? null : date;
}

function pad(value: number): string {
  return String(value).padStart(2, "0");
}

function localDate(isoString: string | undefined): string {
  const date = parseDate(isoString);
  return date ? `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}` : "";
}

function localTime(isoString: string | undefined): string {
  const date = parseDate(isoString);
  return date
    ? `${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`
    : "";
}

function formatHms(totalSeconds: number): string {
  const seconds = Math.round(totalSeconds);
  const hours = Math.floor(seconds / 3600);
  const minutes = Math.floor((seconds % 3600) / 60);
  return `${pad(hours)}:${pad(minutes)}:${pad(seconds % 60)}`;
}

function escapeCsvField(value: string): string {
  if (/[",\r\n]/.test(value)) {
    return `"${value.replace(/"/g, '""')}"`;
  }
  return value;
}
