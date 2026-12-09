/* @vitest-environment jsdom */
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import type { ReportDetailedEntry } from "../../shared/query/report-detailed-entries.ts";
import {
  buildDetailedReportCsv,
  exportDetailedReportCsv,
  exportReportCsv,
} from "./reports-export.ts";

function entry(overrides: Partial<ReportDetailedEntry>): ReportDetailedEntry {
  return {
    billable: false,
    clientName: "",
    description: "",
    id: 1,
    projectName: "",
    seconds: 0,
    start: "2026-03-02T08:00:00Z",
    stop: "2026-03-02T09:30:00Z",
    tagNames: [],
    userId: 1,
    userName: "",
    ...overrides,
  };
}

afterEach(() => {
  vi.restoreAllMocks();
});

describe("buildDetailedReportCsv", () => {
  it("writes one line per entry with member, local dates, durations and tags", () => {
    const csv = buildDetailedReportCsv([
      entry({
        billable: true,
        clientName: "SADEC",
        description: "Weekly sync",
        projectName: "US: SADEC",
        seconds: 5400,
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

  it("quotes fields containing commas, quotes, line feeds or carriage returns", () => {
    const csv = buildDetailedReportCsv([
      entry({ description: 'Fix "export", again\r\nand test', userName: "A" }),
    ]);

    expect(csv).toContain('"Fix ""export"", again\r\nand test"');
  });

  it("leaves the end columns empty when an entry has no stop time", () => {
    const line = buildDetailedReportCsv([entry({ stop: undefined })]).split("\n")[1];
    const fields = line.split(",");

    expect(fields[7]).toBe("");
    expect(fields[8]).toBe("");
  });
});

describe("CSV downloads", () => {
  it("prepends a UTF-8 BOM and names detailed exports detailed-report-<date>.csv", async () => {
    let capturedBlob: Blob | null = null;
    let capturedDownload = "";

    const createObjectURL = vi.spyOn(URL, "createObjectURL").mockImplementation((obj) => {
      capturedBlob = obj as Blob;
      return "blob:test";
    });
    const revokeObjectURL = vi.spyOn(URL, "revokeObjectURL").mockImplementation(() => undefined);
    const click = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (
      this: HTMLAnchorElement,
    ) {
      capturedDownload = this.download;
    });

    exportDetailedReportCsv([entry({ description: "Café", seconds: 3600, userName: "René" })]);

    expect(createObjectURL).toHaveBeenCalledTimes(1);
    expect(revokeObjectURL).toHaveBeenCalledWith("blob:test");
    expect(click).toHaveBeenCalledTimes(1);
    expect(capturedDownload).toMatch(/^detailed-report-\d{4}-\d{2}-\d{2}\.csv$/);
    const bytes = new Uint8Array(await capturedBlob!.arrayBuffer());
    expect(Array.from(bytes.slice(0, 3))).toEqual([0xef, 0xbb, 0xbf]);
    expect(await capturedBlob!.text()).toContain("René");
  });

  it("prepends a UTF-8 BOM and names summary exports report-<date>.csv", async () => {
    let capturedBlob: Blob | null = null;
    let capturedDownload = "";

    vi.spyOn(URL, "createObjectURL").mockImplementation((obj) => {
      capturedBlob = obj as Blob;
      return "blob:summary";
    });
    vi.spyOn(URL, "revokeObjectURL").mockImplementation(() => undefined);
    vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (
      this: HTMLAnchorElement,
    ) {
      capturedDownload = this.download;
    });

    exportReportCsv(
      [
        {
          clientName: "Acme",
          color: "#000",
          duration: "1:00:00",
          memberCount: 1,
          members: [],
          name: "Website\r\nRedesign",
          seconds: 3600,
          shareLabel: "100%",
          shareValue: 1,
        },
      ],
      "1:00:00",
    );

    expect(capturedDownload).toMatch(/^report-\d{4}-\d{2}-\d{2}\.csv$/);
    const bytes = new Uint8Array(await capturedBlob!.arrayBuffer());
    expect(Array.from(bytes.slice(0, 3))).toEqual([0xef, 0xbb, 0xbf]);
    expect(await capturedBlob!.text()).toContain('"Website\r\nRedesign"');
  });
});
