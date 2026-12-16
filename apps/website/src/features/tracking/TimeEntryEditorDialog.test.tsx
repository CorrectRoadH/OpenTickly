/* @vitest-environment jsdom */
import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vite-plus/test";

import { TimeEntryEditorDialog } from "./TimeEntryEditorDialog.tsx";
import { TimerBarProjectPicker } from "./TimerBarProjectPicker.tsx";

vi.mock("react-i18next", async (importOriginal) => ({
  ...(await importOriginal<typeof import("react-i18next")>()),
  useTranslation: () => ({ t: (key: string) => key, i18n: { language: "en" } }),
}));

function renderEditor(isNewEntry: boolean, selectedTaskId?: number) {
  render(
    <TimeEntryEditorDialog
      anchor={{ height: 30, left: 0, top: 0, width: 100 }}
      currentWorkspaceId={1}
      description={isNewEntry ? "" : "Existing entry"}
      durationFormat="improved"
      entry={selectedTaskId ? { task_id: 5, tag_ids: [6] } : {}}
      isCreatingProject={false}
      isCreatingTag={false}
      isNewEntry={isNewEntry}
      isPrimaryActionPending={false}
      isSaving={false}
      onClose={vi.fn()}
      onCreateProject={vi.fn()}
      onCreateTag={vi.fn()}
      onDescriptionChange={vi.fn()}
      onProjectSelect={vi.fn()}
      onSave={vi.fn()}
      onStartTimeChange={vi.fn()}
      onStopTimeChange={vi.fn()}
      onTagToggle={vi.fn()}
      onWorkspaceSelect={vi.fn()}
      primaryActionIcon="play"
      primaryActionLabel="Start"
      projects={[]}
      selectedTagIds={selectedTaskId ? [9] : []}
      selectedProjectId={selectedTaskId ? 7 : null}
      selectedTaskId={selectedTaskId}
      tags={[]}
      timeofdayFormat="HH:mm"
      timezone="UTC"
      workspaces={[]}
    />,
  );
}

it("copies the current selection instead of the saved task and tags", () => {
  const writeText = vi.fn().mockResolvedValue(undefined);
  vi.stubGlobal("navigator", { clipboard: { writeText } });
  try {
    renderEditor(false, 8);
    fireEvent.click(screen.getByRole("button", { name: "entryActions" }));
    fireEvent.click(screen.getByText("copyStartLink"));
    expect(writeText).toHaveBeenCalledWith(
      window.location.origin + "/timer?description=Existing+entry&project_id=7&task_id=8&tag_ids=9",
    );
  } finally {
    vi.unstubAllGlobals();
  }
});

describe("TimeEntryEditorDialog focus", () => {
  it("focuses the description on opening a new entry", () => {
    renderEditor(true);
    expect(document.activeElement).toBe(screen.getByPlaceholderText("addDescriptionPlaceholder"));
  });

  it("focuses project search when opened while editing an existing entry", () => {
    renderEditor(false);
    expect(document.activeElement).not.toBe(
      screen.getByPlaceholderText("addDescriptionPlaceholder"),
    );
    fireEvent.click(screen.getByRole("button", { name: "Select project" }));
    expect(document.activeElement).toBe(screen.getByPlaceholderText("searchByProjectTaskOrClient"));
  });
});

describe("TimerBarProjectPicker focus", () => {
  it("focuses project search and dismisses the picker when focus leaves", () => {
    render(
      <>
        <TimerBarProjectPicker
          draftProjectId={null}
          draftTaskId={null}
          onProjectSelect={vi.fn()}
          onTaskSelect={vi.fn()}
          projectOptions={[]}
          runningEntry={null}
          tasks={[]}
          workspaceName="Workspace"
        />
        <button type="button">Outside</button>
      </>,
    );

    const trigger = screen.getByRole("button", { name: "Add a project" });
    trigger.focus();
    fireEvent.click(trigger);
    const search = screen.getByPlaceholderText("searchByProjectTaskOrClient");
    expect(document.activeElement).toBe(search);
    fireEvent.focusOut(search, { relatedTarget: screen.getByRole("button", { name: "Outside" }) });
    expect(screen.queryByPlaceholderText("searchByProjectTaskOrClient")).toBeNull();
  });
});
