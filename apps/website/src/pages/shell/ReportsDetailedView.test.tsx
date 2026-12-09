/* @vitest-environment jsdom */
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { ReportsDetailedView } from "./ReportsDetailedView.tsx";

vi.mock("../../shared/query/useUserPreferences.ts", () => ({
  useUserPreferences: () => ({ durationFormat: "improved" }),
}));

vi.mock("react-i18next", async (importOriginal) => {
  const actual = await importOriginal<typeof import("react-i18next")>();
  return { ...actual, useTranslation: () => ({ t: (key: string) => key }) };
});

afterEach(cleanup);

describe("ReportsDetailedView", () => {
  it("lists entries tracked by teammates with a member column", () => {
    const base = {
      billable: false,
      clientName: "",
      description: "Pairing",
      projectName: "Website",
      seconds: 1800,
      start: "2026-03-23T09:00:00+00:00",
      stop: "2026-03-23T09:30:00+00:00",
      tagNames: [],
    };
    render(
      <ReportsDetailedView
        isError={false}
        isPending={false}
        rows={[
          { ...base, id: 2, userId: 2, userName: "Teammate" },
          { ...base, id: 1, userId: 1, userName: "Admin" },
        ]}
      />,
    );

    const rows = screen.getAllByTestId("reports-detailed-row");
    expect(rows.map((row) => row.firstElementChild?.textContent)).toEqual(["Teammate", "Admin"]);
    expect(screen.getByRole("columnheader", { name: "member" })).toBeTruthy();
    expect(screen.getByTestId("reports-detailed-table").textContent).toContain("1:00:00");
    const startCell = rows[0]?.children[5]?.textContent?.trim();
    expect(startCell).toMatch(/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}$/);
  });
});
