/* @vitest-environment jsdom */
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { toast } from "sonner";
import { beforeEach, describe, expect, it, vi } from "vite-plus/test";

import type { GithubComTogglTogglApiInternalModelsTimeEntry } from "../../shared/api/generated/public-track/types.gen.ts";
import { MobileTimeEntryEditor } from "./MobileTimeEntryEditor.tsx";

const mockUseSession = vi.fn();
const mockUseUpdateTimeEntryMutation = vi.fn();
const mockUseDeleteTimeEntryMutation = vi.fn();
const mockUseProjectsQuery = vi.fn();
const mockUseTagsQuery = vi.fn();
const mockUseTasksQuery = vi.fn();

vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: (key: string) => key,
  }),
  initReactI18next: { type: "3rdParty", init: () => undefined },
}));

vi.mock("sonner", () => ({
  toast: { error: vi.fn() },
}));

vi.mock("../../app/i18n.ts", () => ({
  default: {
    language: "en",
    changeLanguage: vi.fn(),
  },
}));

vi.mock("../../shared/session/session-context.tsx", () => ({
  useSession: () => mockUseSession(),
}));

vi.mock("../../shared/query/web-shell.ts", () => ({
  useUpdateTimeEntryMutation: () => mockUseUpdateTimeEntryMutation(),
  useDeleteTimeEntryMutation: () => mockUseDeleteTimeEntryMutation(),
  useProjectsQuery: (...args: unknown[]) => mockUseProjectsQuery(...args),
  useTagsQuery: (...args: unknown[]) => mockUseTagsQuery(...args),
  useTasksQuery: (...args: unknown[]) => mockUseTasksQuery(...args),
}));

vi.mock("../../shared/query/useUserPreferences.ts", () => ({
  useUserPreferences: () => ({ durationFormat: "improved" }),
}));

function makeEntry(
  overrides?: Partial<GithubComTogglTogglApiInternalModelsTimeEntry>,
): GithubComTogglTogglApiInternalModelsTimeEntry {
  return {
    id: 4242,
    workspace_id: 1,
    wid: 1,
    description: "existing description",
    start: "2026-03-30T10:00:00Z",
    stop: "2026-03-30T11:00:00Z",
    duration: 3600,
    billable: false,
    tag_ids: [],
    project_id: null,
    task_id: null,
    ...overrides,
  };
}

describe("MobileTimeEntryEditor — modal closes instantly, mutation runs in background", () => {
  const entry = makeEntry();

  beforeEach(() => {
    vi.clearAllMocks();
    mockUseSession.mockReturnValue({
      currentWorkspace: { id: 1 },
      user: { timezone: "UTC" },
    });
    mockUseProjectsQuery.mockReturnValue({ data: [] });
    mockUseTagsQuery.mockReturnValue({ data: [] });
    mockUseTasksQuery.mockReturnValue({ data: { data: [] } });
  });

  it("calls onClose synchronously when Save is tapped, without awaiting the server", () => {
    const onClose = vi.fn();
    // mutation hangs forever — simulates slow network
    const updateMutateAsync = vi.fn(() => new Promise(() => {}));
    mockUseUpdateTimeEntryMutation.mockReturnValue({
      mutateAsync: updateMutateAsync,
      isPending: false,
    });
    mockUseDeleteTimeEntryMutation.mockReturnValue({
      mutateAsync: vi.fn(() => new Promise(() => {})),
      isPending: false,
    });

    render(<MobileTimeEntryEditor entry={entry} onClose={onClose} />);

    fireEvent.click(screen.getByRole("button", { name: "saveChanges" }));

    // The modal must close immediately — the optimistic cache update
    // already reflected the edit in the list/timer, so holding the
    // modal open waiting for the server response is the remaining lag.
    expect(onClose).toHaveBeenCalledTimes(1);
    // And the mutation must still be fired (in the background).
    expect(updateMutateAsync).toHaveBeenCalledTimes(1);
  });

  it("calls onClose synchronously when Delete is tapped, without awaiting the server", () => {
    const onClose = vi.fn();
    const deleteMutateAsync = vi.fn(() => new Promise(() => {}));
    mockUseUpdateTimeEntryMutation.mockReturnValue({
      mutateAsync: vi.fn(() => new Promise(() => {})),
      isPending: false,
    });
    mockUseDeleteTimeEntryMutation.mockReturnValue({
      mutateAsync: deleteMutateAsync,
      isPending: false,
    });

    render(<MobileTimeEntryEditor entry={entry} onClose={onClose} />);

    fireEvent.click(screen.getByRole("button", { name: "deleteThisTimeEntry" }));

    expect(onClose).toHaveBeenCalledTimes(1);
    expect(deleteMutateAsync).toHaveBeenCalledTimes(1);
  });

  it("reports an update failure after closing optimistically", async () => {
    const updateMutateAsync = vi.fn().mockRejectedValue(new Error("update failed"));
    mockUseUpdateTimeEntryMutation.mockReturnValue({
      mutateAsync: updateMutateAsync,
      isPending: false,
    });
    mockUseDeleteTimeEntryMutation.mockReturnValue({ mutateAsync: vi.fn(), isPending: false });

    render(<MobileTimeEntryEditor entry={entry} onClose={vi.fn()} />);
    fireEvent.click(screen.getByRole("button", { name: "saveChanges" }));

    await waitFor(() => expect(toast.error).toHaveBeenCalledWith("failedToSaveTimeEntry"));
  });

  it("reports a delete failure after closing optimistically", async () => {
    const deleteMutateAsync = vi.fn().mockRejectedValue(new Error("delete failed"));
    mockUseUpdateTimeEntryMutation.mockReturnValue({ mutateAsync: vi.fn(), isPending: false });
    mockUseDeleteTimeEntryMutation.mockReturnValue({
      mutateAsync: deleteMutateAsync,
      isPending: false,
    });

    render(<MobileTimeEntryEditor entry={entry} onClose={vi.fn()} />);
    fireEvent.click(screen.getByRole("button", { name: "deleteThisTimeEntry" }));

    await waitFor(() => expect(toast.error).toHaveBeenCalledWith("failedToDeleteTimeEntry"));
  });

  it("exposes the editor, its pickers, and the time sheet as labelled modal dialogs", () => {
    mockUseUpdateTimeEntryMutation.mockReturnValue({ mutateAsync: vi.fn(), isPending: false });
    mockUseDeleteTimeEntryMutation.mockReturnValue({ mutateAsync: vi.fn(), isPending: false });

    render(<MobileTimeEntryEditor entry={entry} onClose={vi.fn()} />);
    expect(screen.getByRole("dialog", { name: "editEntry" })).toHaveAttribute("aria-modal", "true");

    fireEvent.click(screen.getByTestId("mobile-project-trigger"));
    expect(screen.getByRole("dialog", { name: "project" })).toHaveAttribute("aria-modal", "true");
    fireEvent.click(screen.getByRole("button", { name: "closePickerLabel" }));

    fireEvent.click(screen.getByTestId("mobile-start-time-trigger"));
    expect(screen.getByRole("dialog", { name: "editStartTime" })).toHaveAttribute(
      "aria-modal",
      "true",
    );
  });

  it("does not show noMatches when a search matches a task name", () => {
    mockUseProjectsQuery.mockReturnValue({
      data: [{ id: 10, name: "Alpha", active: true, color: "#00ff00" }],
    });
    mockUseTasksQuery.mockReturnValue({
      data: { data: [{ id: 99, name: "Design Audit", project_id: 10, active: true }] },
    });
    mockUseUpdateTimeEntryMutation.mockReturnValue({ mutateAsync: vi.fn(), isPending: false });
    mockUseDeleteTimeEntryMutation.mockReturnValue({ mutateAsync: vi.fn(), isPending: false });

    render(<MobileTimeEntryEditor entry={entry} onClose={vi.fn()} />);
    fireEvent.click(screen.getByTestId("mobile-project-trigger"));

    const picker = screen.getByTestId("mobile-project-picker");
    const searchInput = within(picker).getByRole("textbox");
    fireEvent.change(searchInput, { target: { value: "Audit" } });

    expect(within(picker).getByText("Design Audit")).toBeTruthy();
    expect(within(picker).queryByText("noMatches")).toBeNull();
  });
});
