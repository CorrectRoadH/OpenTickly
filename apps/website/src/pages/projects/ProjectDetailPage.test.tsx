/* @vitest-environment jsdom */

import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { ProjectDetailPage } from "./ProjectDetailPage.tsx";

const mockUseSession = vi.fn();
const mockUseProjectDetailQuery = vi.fn();
const mockUseProjectMembersQuery = vi.fn();
const mockUseProjectStatisticsQuery = vi.fn();
const mockUsePreferencesQuery = vi.fn();
const mockUseWorkspaceMembersQuery = vi.fn();
const mockMutateAsync = vi.fn();
const mockUpdateProjectMutateAsync = vi.fn();
const mockUseUpdateProjectMemberMutation = vi.fn();

vi.mock("@tanstack/react-router", () => ({
  Link: ({
    children,
    to,
    ...props
  }: {
    children: React.ReactNode;
    to: string;
    [key: string]: unknown;
  }) => (
    <a href={to} {...props}>
      {children}
    </a>
  ),
}));

vi.mock("../../shared/session/session-context.tsx", () => ({
  useSession: () => mockUseSession(),
}));

vi.mock("../../shared/query/web-shell.ts", () => ({
  useClientsQuery: () => ({ data: [] }),
  useCreateClientMutation: () => ({ isPending: false, mutateAsync: vi.fn() }),
  useCreateProjectMutation: () => ({ isPending: false, mutateAsync: vi.fn() }),
  useProjectDetailQuery: (...args: unknown[]) => mockUseProjectDetailQuery(...args),
  useProjectMembersQuery: (...args: unknown[]) => mockUseProjectMembersQuery(...args),
  useProjectStatisticsQuery: (...args: unknown[]) => mockUseProjectStatisticsQuery(...args),
  usePreferencesQuery: (...args: unknown[]) => mockUsePreferencesQuery(...args),
  useUpdateProjectMemberMutation: (...args: unknown[]) =>
    mockUseUpdateProjectMemberMutation(...args),
  useUpdateProjectMutation: () => ({
    isPending: false,
    mutateAsync: mockUpdateProjectMutateAsync,
  }),
  useWorkspaceMembersQuery: (...args: unknown[]) => mockUseWorkspaceMembersQuery(...args),
}));

describe("ProjectDetailPage", () => {
  beforeEach(() => {
    vi.clearAllMocks();

    mockUseSession.mockReturnValue({
      currentWorkspace: {
        id: 2,
        isAdmin: true,
        isPremium: true,
      },
      user: {
        fullName: "CtrdH",
      },
    });
    mockMutateAsync.mockResolvedValue({});
    mockUpdateProjectMutateAsync.mockResolvedValue({});
    mockUseUpdateProjectMemberMutation.mockReturnValue({
      isPending: false,
      mutateAsync: mockMutateAsync,
    });
    mockUseProjectDetailQuery.mockReturnValue({
      data: {
        actual_seconds: 20160,
        billable: false,
        id: 5,
        is_private: false,
        name: "toggl CLI",
      },
      isError: false,
      isPending: false,
    });
    mockUseProjectMembersQuery.mockReturnValue({
      data: [
        {
          id: 5000099,
          labor_cost: 45,
          manager: true,
          project_id: 5,
          rate: 120,
          user_id: 99,
        },
      ],
      isPending: false,
    });
    mockUseProjectStatisticsQuery.mockReturnValue({
      data: {
        earliest_time_entry: "2026-03-01T02:00:00Z",
        latest_time_entry: "2026-03-06T09:36:00Z",
      },
    });
    mockUsePreferencesQuery.mockReturnValue({
      data: {
        duration_format: "improved",
      },
    });
    mockUseWorkspaceMembersQuery.mockReturnValue({
      data: {
        members: [],
      },
    });
  });

  it("renders the canonical project team view", () => {
    render(<ProjectDetailPage projectId={5} workspaceId={2} />);

    expect(screen.getAllByText("toggl CLI").length).toBeGreaterThan(0);
    expect(screen.getByText("5:36:00")).toBeTruthy();
    expect(screen.getByText("0:00:00")).toBeTruthy();
    expect(screen.getByText("CtrdH")).toBeTruthy();
    expect(screen.getByText("Manager")).toBeTruthy();
  });

  it("lets workspace admins edit a member billable rate with change mode", async () => {
    render(<ProjectDetailPage projectId={5} workspaceId={2} />);

    fireEvent.click(screen.getByRole("button", { name: "Edit rate for CtrdH" }));

    const input = screen.getByDisplayValue("120.00");
    fireEvent.change(input, { target: { value: "135.5" } });
    fireEvent.change(screen.getByLabelText("Apply rate change"), {
      target: { value: "start-today" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => {
      expect(mockMutateAsync).toHaveBeenCalledWith({
        projectId: 5,
        projectUserId: 5000099,
        rate: 135.5,
        rateChangeMode: "start-today",
      });
    });
  });

  it("lets workspace admins edit a member labor cost", async () => {
    render(<ProjectDetailPage projectId={5} workspaceId={2} />);

    fireEvent.click(screen.getByRole("button", { name: "Edit cost for CtrdH" }));

    const input = screen.getByDisplayValue("45.00");
    fireEvent.change(input, { target: { value: "60" } });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => {
      expect(mockMutateAsync).toHaveBeenCalledWith({
        laborCost: 60,
        laborCostChangeMode: "override-all",
        projectId: 5,
        projectUserId: 5000099,
      });
    });
  });

  it("rejects non-positive rates without calling the mutation", () => {
    render(<ProjectDetailPage projectId={5} workspaceId={2} />);

    fireEvent.click(screen.getByRole("button", { name: "Edit rate for CtrdH" }));
    fireEvent.change(screen.getByDisplayValue("120.00"), { target: { value: "0" } });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));

    expect(mockMutateAsync).not.toHaveBeenCalled();
    expect(screen.getByText("Enter a rate greater than 0.")).toBeTruthy();
  });

  it("keeps rate and cost read-only for non-admin members", () => {
    mockUseSession.mockReturnValue({
      currentWorkspace: {
        id: 2,
        isAdmin: false,
        isPremium: true,
      },
      user: {
        fullName: "CtrdH",
      },
    });

    render(<ProjectDetailPage projectId={5} workspaceId={2} />);

    expect(screen.queryByRole("button", { name: "Edit rate for CtrdH" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Edit cost for CtrdH" })).toBeNull();
    expect(screen.getByText("$120.00")).toBeTruthy();
  });

  it("opens the project editor dialog from the Edit project header button", async () => {
    render(<ProjectDetailPage projectId={5} workspaceId={2} />);

    fireEvent.click(screen.getByRole("button", { name: "Edit project" }));

    const dialog = screen.getByTestId("project-editor-dialog");
    expect(dialog).toBeTruthy();
    const nameInput = screen.getByRole("textbox", { name: "Project name" });
    expect((nameInput as HTMLInputElement).value).toBe("toggl CLI");

    fireEvent.change(nameInput, { target: { value: "toggl CLI v2" } });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => {
      expect(mockUpdateProjectMutateAsync).toHaveBeenCalledWith(
        expect.objectContaining({
          name: "toggl CLI v2",
          projectId: 5,
        }),
      );
    });
    await waitFor(() => {
      expect(screen.queryByTestId("project-editor-dialog")).toBeNull();
    });
  });

  it("formats member rate and labor cost using the workspace currency", () => {
    mockUseSession.mockReturnValue({
      currentWorkspace: {
        defaultCurrency: "EUR",
        id: 2,
        isAdmin: true,
        isPremium: true,
      },
      user: {
        fullName: "CtrdH",
      },
    });

    render(<ProjectDetailPage projectId={5} workspaceId={2} />);

    expect(screen.getByRole("button", { name: "Edit rate for CtrdH" }).textContent).toContain("€");
    expect(screen.getByRole("button", { name: "Edit rate for CtrdH" }).textContent).not.toContain(
      "$",
    );
    expect(screen.getByRole("button", { name: "Edit cost for CtrdH" }).textContent).toContain("€");
    expect(screen.getByRole("button", { name: "Edit cost for CtrdH" }).textContent).not.toContain(
      "$",
    );
  });

  it("prefers project currency over workspace currency when set", () => {
    mockUseSession.mockReturnValue({
      currentWorkspace: {
        defaultCurrency: "EUR",
        id: 2,
        isAdmin: false,
        isPremium: true,
      },
      user: {
        fullName: "CtrdH",
      },
    });
    mockUseProjectDetailQuery.mockReturnValue({
      data: {
        actual_seconds: 20160,
        billable: true,
        currency: "GBP",
        id: 5,
        is_private: false,
        name: "toggl CLI",
      },
      isError: false,
      isPending: false,
    });

    render(<ProjectDetailPage projectId={5} workspaceId={2} />);

    expect(screen.getByText(/£.*120\.00|120\.00.*£/)).toBeTruthy();
    expect(screen.getByText(/£.*45\.00|45\.00.*£/)).toBeTruthy();
  });
});
