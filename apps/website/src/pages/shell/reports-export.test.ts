import { describe, expect, it } from "vite-plus/test";

import type { ReportDetailedEntry } from "../../shared/query/report-detailed-entries.ts";
import { buildDetailedReportCsv } from "./reports-export.ts";

function entry(overrides: Partial<ReportDetailedEntry>): ReportDetailedEntry {
  return {
    billable: false,
    clientName: "",
    description: "",
    durationSeconds: 0,
    id: 1,
    projectId: null,
    projectName: "",
    start: "2026-03-02T08:00:00Z",
    stop: "2026-03-02T09:30:00Z",
    tagNames: [],
    userName: "",
    ...overrides,
  };
}

describe("buildDetailedReportCsv", () => {
  it("writes one line per entry with the member, durations and tags", () => {
    const csv = buildDetailedReportCsv([
      entry({
        billable: true,
        clientName: "SADEC",
        description: "Weekly sync",
        durationSeconds: 5400,
        projectName: "US: SADEC",
        tagNames: ["meeting", "remote"],
        userName: "Jane Doe",
      }),
    ]);
    const [header, line] = csv.split("\n");

    expect(header).toBe(
      "User,Client,Project,Description,Billable,Start date,Start time,End date,End time,Duration,Duration (decimal hours),Tags",
    );
    expect(line).toMatch(
      /^Jane Doe,SADEC,US: SADEC,Weekly sync,Yes,\d{4}-\d{2}-\d{2},\d{2}:\d{2}:\d{2},\d{4}-\d{2}-\d{2},\d{2}:\d{2}:\d{2},01:30:00,1\.50,"meeting, remote"$/,
    );
  });

  it("quotes fields containing commas, quotes or line breaks", () => {
    const csv = buildDetailedReportCsv([
      entry({ description: 'Fix "export", again\nand test', userName: "A" }),
    ]);

    expect(csv).toContain('"Fix ""export"", again\nand test"');
  });

  it("leaves the end columns empty when an entry has no stop time", () => {
    const line = buildDetailedReportCsv([entry({ stop: undefined })]).split("\n")[1];
    const fields = line.split(",");

    expect(fields[7]).toBe("");
    expect(fields[8]).toBe("");
  });
});
