import { type ReactElement, useState } from "react";
import { useTranslation } from "react-i18next";
import { MobileStartLink } from "./MobileStartLink.tsx";
import { ChevronRight } from "lucide-react";
import { toast } from "sonner";

import type { GithubComTogglTogglApiInternalModelsTimeEntry } from "../../shared/api/generated/public-track/types.gen.ts";
import { resolveTimeEntryProjectId } from "../../features/tracking/time-entry-ids.ts";
import { normalizeProjects, normalizeTags } from "../../features/tracking/useWorkspaceData.ts";
import { useUserPreferences } from "../../shared/query/useUserPreferences.ts";
import {
  useDeleteTimeEntryMutation,
  useProjectsQuery,
  useTagsQuery,
  useTasksQuery,
  useUpdateTimeEntryMutation,
} from "../../shared/query/web-shell.ts";
import { useSession } from "../../shared/session/session-context.tsx";
import { TrashIcon } from "../../shared/ui/icons.tsx";
import {
  type MobileActiveTask,
  MobileEntryProjectPicker,
  MobileEntryTagPicker,
} from "./MobileTimeEntryPickers.tsx";
import { MobileTimeEntryTimeSection } from "./MobileTimeEntryTimeSection.tsx";

type MobileTimeEntryEditorProps = {
  entry: GithubComTogglTogglApiInternalModelsTimeEntry;
  onClose: () => void;
};

export function MobileTimeEntryEditor({
  entry,
  onClose,
}: MobileTimeEntryEditorProps): ReactElement {
  const { t: toastT } = useTranslation("toast");
  const { t } = useTranslation(["mobile", "tracking"]);
  const session = useSession();
  const { durationFormat } = useUserPreferences();
  const timezone = session.user.timezone ?? "UTC";
  const workspaceId = entry.workspace_id ?? entry.wid ?? session.currentWorkspace.id;

  const updateMutation = useUpdateTimeEntryMutation();
  const deleteMutation = useDeleteTimeEntryMutation();
  const projectsQuery = useProjectsQuery(workspaceId);
  const tasksQuery = useTasksQuery(workspaceId);
  const tagsQuery = useTagsQuery(workspaceId);

  const [description, setDescription] = useState(entry.description ?? "");
  const [projectId, setProjectId] = useState<number | null>(resolveTimeEntryProjectId(entry));
  const [taskId, setTaskId] = useState<number | null>(entry.task_id ?? entry.tid ?? null);
  const [tagIds, setTagIds] = useState<number[]>(entry.tag_ids ?? []);
  const [billable, setBillable] = useState(entry.billable ?? false);
  const [startIso, setStartIso] = useState(entry.start ?? "");
  const [stopIso, setStopIso] = useState(entry.stop ?? "");
  const [projectPickerOpen, setProjectPickerOpen] = useState(false);
  const [tagPickerOpen, setTagPickerOpen] = useState(false);

  const projects = normalizeProjects(projectsQuery.data);
  const tags = normalizeTags(tagsQuery.data);
  const tasks = (tasksQuery.data?.data ?? []).filter(
    (task): task is typeof task & MobileActiveTask =>
      task.id != null && task.name != null && task.project_id != null && task.active !== false,
  );

  const isRunning = !stopIso;
  const durationSeconds = (() => {
    if (!startIso) return 0;
    const endMs = stopIso ? new Date(stopIso).getTime() : Date.now();
    return Math.round((endMs - new Date(startIso).getTime()) / 1000);
  })();
  const invalidRange = !isRunning && durationSeconds < 0;

  const selectedProject = projects.find((p) => p.id === projectId) ?? null;
  const selectedTask = tasks.find((task) => task.id === taskId) ?? null;
  const selectedTagNames = tagIds
    .map((id) => tags.find((tag) => tag.id === id)?.name)
    .filter(Boolean)
    .join(", ");

  // Close the modal synchronously and fire the mutation in the background.
  // The mutation's onMutate already patched the cache; onError rolls it back.
  function handleSave() {
    if (!entry.id) return;
    onClose();
    void updateMutation
      .mutateAsync({
        request: {
          billable,
          description: description.trim(),
          projectColor: selectedProject?.color ?? null,
          projectId,
          projectName: selectedProject?.name ?? null,
          start: startIso,
          stop: stopIso,
          tagIds,
          taskId,
        },
        timeEntryId: entry.id,
        workspaceId,
      })
      .catch(() => toast.error(toastT("failedToSaveTimeEntry")));
  }

  function handleDelete() {
    if (!entry.id) return;
    onClose();
    void deleteMutation
      .mutateAsync({ timeEntryId: entry.id, workspaceId })
      .catch(() => toast.error(toastT("failedToDeleteTimeEntry")));
  }

  return (
    <div
      aria-label={t("editEntry")}
      aria-modal="true"
      className="visual-viewport-frame safe-area-x z-50 flex flex-col bg-[var(--track-surface)] pb-[env(safe-area-inset-bottom)] text-[var(--track-text)] keyboard-open:pb-0"
      data-testid="mobile-time-entry-editor"
      role="dialog"
      style={{ paddingTop: "env(safe-area-inset-top)" }}
    >
      {projectPickerOpen ? (
        <MobileEntryProjectPicker
          onClose={() => setProjectPickerOpen(false)}
          onSelectProject={(nextProjectId, nextTaskId) => {
            setProjectId(nextProjectId);
            setTaskId(nextTaskId);
          }}
          projectId={projectId}
          projects={projects}
          tasks={tasks}
        />
      ) : null}

      {tagPickerOpen ? (
        <MobileEntryTagPicker
          onClose={() => setTagPickerOpen(false)}
          onToggleTag={(id) =>
            setTagIds((prev) =>
              prev.includes(id) ? prev.filter((item) => item !== id) : [...prev, id],
            )
          }
          tagIds={tagIds}
          tags={tags}
        />
      ) : null}

      {/* Header */}
      <div className="flex h-[52px] shrink-0 items-center justify-between border-b border-[var(--track-border)] px-2">
        <button
          aria-label={t("cancelEditing")}
          className="flex h-11 items-center rounded-full px-3 text-[14px] text-[var(--track-text-muted)] transition active:bg-white/5"
          onClick={onClose}
          type="button"
        >
          {t("cancel")}
        </button>
        <div className="flex items-center gap-2">
          <span className="text-[14px] font-semibold text-white">{t("editEntry")}</span>
          {isRunning ? (
            <span className="flex items-center gap-1 rounded-full bg-[var(--track-accent)]/15 px-2 py-0.5 text-[10px] font-semibold uppercase tracking-wide text-[var(--track-accent)]">
              <span className="inline-block size-[6px] animate-pulse rounded-full bg-[var(--track-accent)]" />
              {t("running")}
            </span>
          ) : null}
        </div>
        <button
          aria-label={t("saveChanges")}
          className="flex h-11 items-center rounded-full px-3 text-[15px] font-semibold text-[var(--track-text-accent)] transition active:bg-white/5 disabled:opacity-60"
          disabled={updateMutation.isPending || invalidRange}
          onClick={() => handleSave()}
          type="button"
        >
          {updateMutation.isPending ? t("saving") : t("save")}
        </button>
      </div>

      {/* Content */}
      <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-3 py-3">
        {/* Description */}
        <div className="rounded-t-xl border-b border-[var(--track-border)] bg-[var(--track-panel)] px-4">
          <input
            aria-label={t("timeEntryDescription")}
            className="w-full bg-transparent py-4 text-base font-medium text-white placeholder-[var(--track-text-muted)] outline-none"
            enterKeyHint="done"
            onChange={(e) => setDescription(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                e.preventDefault();
                (e.currentTarget as HTMLInputElement).blur();
              }
            }}
            placeholder={t("whatAreYouWorkingOn")}
            value={description}
          />
        </div>

        <div className="overflow-hidden rounded-b-xl">
          <FieldRow label={t("project")}>
            <button
              className="flex min-w-0 flex-1 items-center justify-end gap-2 self-stretch transition active:opacity-70"
              data-testid="mobile-project-trigger"
              onClick={() => setProjectPickerOpen(true)}
              type="button"
            >
              {selectedProject ? (
                <>
                  <span
                    className="size-2 shrink-0 rounded-full"
                    style={{ backgroundColor: selectedProject.color ?? "var(--track-text-muted)" }}
                  />
                  <span className="min-w-0 truncate text-[14px] text-white">
                    {selectedTask
                      ? `${selectedProject.name} | ${selectedTask.name}`
                      : selectedProject.name}
                  </span>
                </>
              ) : (
                <span className="text-[14px] text-[var(--track-text-muted)]">{t("noProject")}</span>
              )}
              <ChevronRight className="size-4 shrink-0 text-[var(--track-text-muted)]" />
            </button>
          </FieldRow>

          <FieldRow label={t("tags")}>
            <button
              className="flex min-w-0 flex-1 items-center justify-end gap-2 self-stretch transition active:opacity-70"
              data-testid="mobile-tag-trigger"
              onClick={() => setTagPickerOpen(true)}
              type="button"
            >
              <span className="truncate text-[14px] text-white">
                {selectedTagNames || t("noTags")}
              </span>
              <ChevronRight className="size-4 shrink-0 text-[var(--track-text-muted)]" />
            </button>
          </FieldRow>

          <FieldRow label={t("billable")}>
            <button
              aria-checked={billable}
              aria-label={t("billable")}
              className={`relative h-6 w-11 shrink-0 rounded-full transition-colors ${
                billable ? "bg-[var(--track-accent)]" : "bg-[var(--track-border)]"
              }`}
              onClick={() => setBillable((v) => !v)}
              role="switch"
              type="button"
            >
              <span
                className={`absolute top-[2px] block size-5 rounded-full bg-white shadow transition-transform ${
                  billable ? "translate-x-[22px]" : "translate-x-[2px]"
                }`}
              />
            </button>
          </FieldRow>
        </div>
        <MobileTimeEntryTimeSection
          durationFormat={durationFormat}
          durationSeconds={durationSeconds}
          invalidRange={invalidRange}
          isRunning={isRunning}
          onStartIsoChange={setStartIso}
          onStopIsoChange={setStopIso}
          startIso={startIso}
          stopIso={stopIso}
          timezone={timezone}
        />

        <MobileStartLink {...{ description, projectId, taskId, tagIds, billable }} />
        <div className="py-4">
          <button
            aria-label={t("deleteThisTimeEntry")}
            className="flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--track-panel)] py-3 text-[14px] text-[var(--track-danger-text)] transition hover:bg-[var(--track-danger-surface-muted)] active:scale-[0.98] active:bg-[var(--track-danger-surface-muted)]"
            disabled={deleteMutation.isPending}
            onClick={() => handleDelete()}
            type="button"
          >
            <TrashIcon className="size-4" />
            {deleteMutation.isPending ? t("deletingEntry") : t("deleteEntry")}
          </button>
        </div>
      </div>
    </div>
  );
}

function FieldRow({ children, label }: { children: ReactElement; label: string }): ReactElement {
  return (
    <div className="flex min-h-12 items-center justify-between gap-3 border-b border-[var(--track-border)] bg-[var(--track-panel)] px-4">
      <span className="shrink-0 text-[13px] text-[var(--track-text-muted)]">{label}</span>
      {children}
    </div>
  );
}
