/* @vitest-environment jsdom */
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vite-plus/test";
import { MobileReportPage } from "./MobileReportPage.tsx";

vi.mock("../../app/i18n.ts", () => ({ default: { language: "en" } }));
vi.mock("react-i18next", () => ({ useTranslation: () => ({ t: (key: string) => key }) }));
vi.mock("../../shared/session/session-context.tsx", () => ({
  useSession: () => ({ user: { timezone: "America/Los_Angeles" }, currentWorkspace: { id: 7 } }),
}));
vi.mock("../../shared/query/useUserPreferences.ts", () => ({
  useUserPreferences: () => ({ beginningOfWeek: 0, durationFormat: "improved" }),
}));
const query = vi.fn();
vi.mock("../../shared/query/web-shell.ts", () => ({
  useWorkspaceWeeklyReportQuery: (...args: unknown[]) => query(...args),
}));

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  query.mockReset();
});

test("anchors periods in the account timezone, honors Sunday and navigates leap months", () => {
  vi.useFakeTimers();
  vi.setSystemTime(new Date("2024-03-01T01:00:00Z"));
  query.mockReturnValue({ isSuccess: true, data: { report: [] } });
  render(<MobileReportPage />);
  expect(query).toHaveBeenLastCalledWith(7, { startDate: "2024-02-25", endDate: "2024-03-02" });
  expect(screen.getByTestId("mobile-report-empty-state")).toBeTruthy();
  const click = (name: string) => fireEvent.click(screen.getByRole("button", { name }));
  click("reportMonth");
  expect(query).toHaveBeenLastCalledWith(7, { startDate: "2024-02-01", endDate: "2024-02-29" });
  click("reportNext");
  expect(query).toHaveBeenLastCalledWith(7, { startDate: "2024-03-01", endDate: "2024-03-31" });
  click("reportPrevious");
  click("reportDay");
  fireEvent.change(screen.getByLabelText("reportDate"), { target: { value: "2025-01-01" } });
  click("reportPrevious");
  expect(query).toHaveBeenLastCalledWith(7, { startDate: "2024-12-31", endDate: "2024-12-31" });
});

test("keeps same-name projects distinct and limits daily and member detail to the selection", () => {
  query.mockReturnValue({
    isSuccess: true,
    data: {
      report: [
        {
          project_id: 1,
          project_name: "Design",
          client_name: "North",
          seconds: [3600, 1800],
          user_name: "Ada",
          user_id: 1,
        },
        {
          project_id: 2,
          project_name: "Design",
          client_name: "South",
          seconds: [1800],
          user_name: "Ben",
          user_id: 2,
        },
      ],
    },
  });
  render(<MobileReportPage />);
  const project = screen.getByRole("button", { name: /North/ });
  expect(project.textContent).toContain("75.00%");
  fireEvent.click(project);
  const detail = within(screen.getByTestId("mobile-report-detail"));
  expect(detail.getByText("Ada")).toBeTruthy();
  expect(detail.queryByText("Ben")).toBeNull();
  expect(detail.getByText("1:00:00")).toBeTruthy();
  expect(detail.getByText("0:30:00")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "reportNext" }));
  expect(screen.queryByTestId("mobile-report-detail")).toBeNull();
});

test("shows exact daily durations and groups project shares by client", () => {
  query.mockReturnValue({
    isSuccess: true,
    data: {
      report: [
        { project_id: 1, project_name: "One", client_name: "Studio", seconds: [60, 420] },
        { project_id: 2, project_name: "Two", client_name: "Studio", seconds: [0, 30] },
      ],
    },
  });
  render(<MobileReportPage />);
  fireEvent.click(screen.getByRole("button", { name: /0:01:00/ }));
  expect(screen.getByRole("status").textContent).toContain("0:01:00");
  fireEvent.click(screen.getByRole("button", { name: /0:07:30/ }));
  expect(screen.getByRole("status").textContent).toContain("0:07:30");
  fireEvent.click(screen.getByRole("button", { name: "reportClients" }));
  expect(screen.getByText("Studio").parentElement?.textContent).toContain("100.00%");
  expect(screen.queryByText("One")).toBeNull();
});
