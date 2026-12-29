import { expect, test } from "vite-plus/test";
import { buildReportsPageModel, regroupByClient, regroupByMember } from "./reports-page-data.ts";

const model = buildReportsPageModel({
  timezone: "UTC",
  startDate: "2026-01-01",
  endDate: "2026-01-01",
  report: {
    report: [
      {
        project_id: 1,
        project_name: "General",
        client_name: "A",
        project_hex_color: "#123456",
        user_id: 1,
        user_name: "A",
        seconds: [60],
      },
      {
        project_id: 2,
        project_name: "General",
        client_name: "P",
        project_color: "#654321",
        user_id: 2,
        user_name: "P",
        seconds: [30],
      },
    ],
  },
});

test("same-name projects keep their own colors in the table and chart", () => {
  expect(model.breakdownRows.map((row) => row.color)).toEqual(["#123456", "#654321"]);
  expect(model.distributionSegments.map((row) => row.color)).toEqual(["#123456", "#654321"]);
});

test("client and member colors stay distinct even when the names hash to the same swatch", () => {
  for (const regroup of [regroupByClient, regroupByMember]) {
    const colors = (rows: typeof model.breakdownRows) =>
      Object.fromEntries(regroup(rows).map((row) => [row.name, row.color]));
    const original = colors(model.breakdownRows);
    expect(original.A).not.toBe(original.P);
    expect(colors(model.breakdownRows.toReversed())).toEqual(original);
  }
});
