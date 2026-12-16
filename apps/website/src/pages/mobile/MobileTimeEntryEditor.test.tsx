/* @vitest-environment jsdom */
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { toast } from "sonner";
import { beforeEach, describe, expect, it, vi } from "vite-plus/test";

import type { GithubComTogglTogglApiInternalModelsTimeEntry } from "../../shared/api/generated/public-track/types.gen.ts";
import { MobileTimeEntryEditor } from "./MobileTimeEntryEditor.tsx";

const create = vi.fn();
const favorite = vi.fn();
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
  useCreateTimeEntryMutation: () => ({ mutateAsync: create }),
  useCreateWorkspaceFavoriteMutation: () => ({ mutateAsync: favorite }),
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

  const update = vi.fn();
  beforeEach(() => {
    update.mockResolvedValue({});
    create.mockResolvedValue({ id: 21 });
    favorite.mockResolvedValue({});
    mockUseUpdateTimeEntryMutation.mockReturnValue({ mutateAsync: update });
    mockUseDeleteTimeEntryMutation.mockReturnValue({ mutateAsync: vi.fn() });
  });

  it("creates a calendar selection without an id and updates a moved entry against its original id", () => {
    const selection = { start: "2026-03-30T09:30:00Z", stop: entry.stop };
    const first = render(
      <MobileTimeEntryEditor mode="create" entry={selection} onClose={vi.fn()} />,
    );
    expect(screen.queryByLabelText("deleteThisTimeEntry")).toBeNull();
    fireEvent.click(screen.getByLabelText("saveChanges"));
    expect(create).toHaveBeenCalledWith(expect.objectContaining({ ...selection, duration: 5400 }));
    first.unmount();
    render(
      <MobileTimeEntryEditor
        originalEntry={entry}
        entry={{ ...entry, ...selection, id: 88 }}
        onClose={vi.fn()}
      />,
    );
    fireEvent.click(screen.getByLabelText("saveChanges"));
    expect(update).toHaveBeenCalledWith(
      expect.objectContaining({ timeEntryId: 4242, request: expect.objectContaining(selection) }),
    );
  });

  it("duplicates only on save and keeps all metadata", () => {
    render(
      <MobileTimeEntryEditor
        entry={{ ...entry, project_id: 1, task_id: 2, tag_ids: [3], billable: true }}
        onClose={vi.fn()}
      />,
    );
    fireEvent.click(screen.getByText("duplicateEntry"));
    expect(create).not.toHaveBeenCalled();
    expect(screen.queryByLabelText("deleteThisTimeEntry")).toBeNull();
    fireEvent.change(screen.getByLabelText("timeEntryDescription"), { target: { value: "Copy" } });
    fireEvent.click(screen.getByLabelText("saveChanges"));
    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({
        description: "Copy",
        duration: 3600,
        projectId: 1,
        taskId: 2,
        tagIds: [3],
        billable: true,
      }),
    );
    expect(update).not.toHaveBeenCalled();
  });

  it("favorites current fields without writing a time entry", async () => {
    render(<MobileTimeEntryEditor entry={entry} onClose={vi.fn()} />);
    fireEvent.click(screen.getByText("favoriteEntry"));
    await waitFor(() =>
      expect(favorite).toHaveBeenCalledWith(
        expect.objectContaining({ description: entry.description }),
      ),
    );
    expect(update).not.toHaveBeenCalled();
    expect(create).not.toHaveBeenCalled();
  });

  it("splits into consecutive intervals at the chosen interior second", async () => {
    render(<MobileTimeEntryEditor entry={entry} onClose={vi.fn()} />);
    fireEvent.click(screen.getByText("splitEntry"));
    fireEvent.change(screen.getByRole("slider"), { target: { value: "900" } });
    fireEvent.click(screen.getByText("confirmEntrySplit"));
    const split = "2026-03-30T10:15:00.000Z";
    await waitFor(() => expect(update).toHaveBeenCalled());
    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({ start: split, stop: entry.stop, duration: 2700 }),
    );
    expect(create).toHaveBeenCalledBefore(update);
    expect(update).toHaveBeenCalledWith(
      expect.objectContaining({
        timeEntryId: 4242,
        request: expect.objectContaining({ start: entry.start, stop: split }),
      }),
    );
  });

  it("does not split or duplicate running entries", () => {
    render(
      <MobileTimeEntryEditor
        entry={{ ...entry, stop: undefined, duration: -1 }}
        onClose={vi.fn()}
      />,
    );
    expect(screen.queryByText("duplicateEntry")).toBeNull();
    expect(screen.queryByText("splitEntry")).toBeNull();
  });

  it("calls onClose synchronously when Save is tapped, without awaiting the server", () => {
    const onClose = vi.fn();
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

    expect(onClose).toHaveBeenCalledTimes(1);
    expect(updateMutateAsync).toHaveBeenCalledTimes(1);
  });

  it("calls onClose synchronously when deletion is confirmed, without awaiting the server", () => {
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
    expect(deleteMutateAsync).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "confirmEntryDelete" }));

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
    expect(deleteMutateAsync).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "confirmEntryDelete" }));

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
