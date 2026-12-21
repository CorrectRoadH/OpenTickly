/* @vitest-environment jsdom */

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { BillableRatesContent } from "./BillableRatesPage.tsx";

const mockCreateRate = vi.fn();
const mockGetRatesByLevel = vi.fn();
const mockPutWorkspaces = vi.fn();
const mockUseWorkspaceMembersQuery = vi.fn();

vi.mock("../../shared/session/session-context.tsx", () => ({
  useSession: () => ({
    currentWorkspace: {
      defaultCurrency: "EUR",
      defaultHourlyRate: 106,
      id: 7,
      isAdmin: true,
      isPremium: true,
    },
    user: { fullName: "Rates Admin" },
  }),
}));

vi.mock("../../shared/api/public/track/index.ts", () => ({
  createRate: (...args: unknown[]) => mockCreateRate(...args),
  getRatesByLevel: (...args: unknown[]) => mockGetRatesByLevel(...args),
  putWorkspaces: (...args: unknown[]) => mockPutWorkspaces(...args),
}));

vi.mock("../../shared/query/web-shell.ts", () => ({
  sessionQueryKey: ["session"],
  useWorkspaceMembersQuery: (...args: unknown[]) => mockUseWorkspaceMembersQuery(...args),
}));

function renderPage() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={queryClient}>
      <BillableRatesContent />
    </QueryClientProvider>,
  );
}

describe("BillableRatesContent", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockGetRatesByLevel.mockImplementation(({ path, query }) => {
      if (path.level === "workspace") {
        return Promise.resolve({
          data: [{ amount: 106, id: 1, start: "2026-01-01T00:00:00Z" }],
        });
      }
      if (query?.type === "labor_costs") {
        return Promise.resolve({
          data: [{ amount: 45, id: 3, start: "2026-01-01T00:00:00Z" }],
        });
      }
      return Promise.resolve({
        data: [{ amount: 85, id: 2, start: "2026-01-01T00:00:00Z" }],
      });
    });
    mockPutWorkspaces.mockResolvedValue({
      data: { default_currency: "EUR", default_hourly_rate: 42.5 },
    });
    mockCreateRate.mockResolvedValue({ data: undefined });
    mockUseWorkspaceMembersQuery.mockReturnValue({
      data: {
        members: [
          {
            email: "alice@example.com",
            id: 11,
            name: "Alice",
            status: "joined",
            user_id: 99,
          },
        ],
      },
      isPending: false,
    });
  });

  it("displays and saves workspace hourly rate in currency units without x100 scaling", async () => {
    renderPage();

    const rateInput = await screen.findByLabelText("Hourly Rate");
    await waitFor(() => {
      expect((rateInput as HTMLInputElement).value).toBe("106.00");
    });

    fireEvent.change(rateInput, { target: { value: "42.50" } });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => {
      expect(mockPutWorkspaces).toHaveBeenCalledWith({
        body: {
          default_currency: "EUR",
          default_hourly_rate: 42.5,
        },
        path: { workspace_id: 7 },
      });
    });
  });

  it("displays and saves workspace member rate and labor cost in currency units", async () => {
    renderPage();

    await waitFor(() => {
      expect(screen.getByDisplayValue("85.00")).toBeTruthy();
      expect(screen.getByDisplayValue("45.00")).toBeTruthy();
    });

    fireEvent.change(screen.getByDisplayValue("85.00"), { target: { value: "95.5" } });
    fireEvent.change(screen.getByDisplayValue("45.00"), { target: { value: "50" } });

    const saveButtons = screen.getAllByRole("button", { name: "Save" });
    fireEvent.click(saveButtons[saveButtons.length - 1]);

    await waitFor(() => {
      expect(mockCreateRate).toHaveBeenCalledWith({
        body: {
          amount: 95.5,
          level: "workspace_user",
          level_id: 11,
          mode: "override-all",
          type: "billable_rates",
        },
        path: { workspace_id: 7 },
      });
      expect(mockCreateRate).toHaveBeenCalledWith({
        body: {
          amount: 50,
          level: "workspace_user",
          level_id: 11,
          mode: "override-all",
          type: "labor_costs",
        },
        path: { workspace_id: 7 },
      });
    });
  });
});
