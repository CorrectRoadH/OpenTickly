import { describe, expect, it } from "vite-plus/test";

import type { ReportDetailedEntry } from "../../shared/query/report-detailed-entries.ts";
import { buildDetailedReportCsv } from "./reports-export.ts";
import { selectDetailedRows } from "./reports-detailed-rows.ts";

function entry(overrides: Partial<ReportDetailedEntry>): ReportDetailedEntry {
  return {
    billable: false,
    clientName: "",
    description: "",
    id: 1,
    projectName: "",
    seconds: 3600,
    start: "2026-03-23T09:00:00+00:00",
    stop: "2026-03-23T10:00:00+00:00",
    tagNames: [],
    userId: 1,
    userName: "Admin",
    ...overrides,
  };
}

const teamEntries = [
  entry({
    id: 1,
    userId: 1,
    userName: "Admin",
    clientName: "Acme",
    start: "2026-03-23T09:00:00+00:00",
  }),
  entry({
    id: 2,
    userId: 2,
    userName: "Teammate",
    clientName: "Acme",
    start: "2026-03-24T09:00:00+00:00",
  }),
  entry({
    id: 3,
    userId: 3,
    userName: "Contractor",
    clientName: "Globex",
    start: "2026-03-25T09:00:00+00:00",
  }),
];

describe("selectDetailedRows", () => {
  it("keeps every member's entries, newest first, when no filter is set", () => {
    expect(selectDetailedRows(teamEntries, [], []).map((row) => row.id)).toEqual([3, 2, 1]);
  });

  it("applies the same name-based member and client filters as Summary", () => {
    expect(selectDetailedRows(teamEntries, ["Teammate"], []).map((row) => row.id)).toEqual([2]);
    expect(selectDetailedRows(teamEntries, [], ["Acme"]).map((row) => row.id)).toEqual([2, 1]);
    expect(selectDetailedRows(teamEntries, ["Contractor"], ["Acme"])).toEqual([]);
  });
});

describe("buildDetailedReportCsv", () => {
  it("writes one line per entry labelled with its member", () => {
    const csv = buildDetailedReportCsv(
      [
        entry({
          billable: true,
          clientName: "Acme",
          description: 'Review, "final"',
          projectName: "Website",
          tagNames: ["design", "qa"],
          userName: "Teammate",
        }),
      ],
      "improved",
    );

    expect(csv.split("\n")).toEqual([
      "User,Description,Project,Client,Start,Stop,Duration,Tags,Billable",
      'Teammate,"Review, ""final""",Website,Acme,2026-03-23T09:00:00+00:00,2026-03-23T10:00:00+00:00,1:00:00,"design, qa",Yes',
    ]);
  });
});
