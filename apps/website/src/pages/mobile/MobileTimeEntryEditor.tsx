import { useState } from "react";
import { useTranslation } from "react-i18next";
import { AtSign, Hash, DollarSign } from "lucide-react";
import { toast } from "sonner";
import type { GithubComTogglTogglApiInternalModelsTimeEntry as Entry } from "../../shared/api/generated/public-track/types.gen.ts";
import { resolveTimeEntryProjectId } from "../../features/tracking/time-entry-ids.ts";
import { normalizeProjects, normalizeTags } from "../../features/tracking/useWorkspaceData.ts";
import { formatClockDuration } from "../../features/tracking/overview-data.ts";
import { useUserPreferences } from "../../shared/query/useUserPreferences.ts";
import {
  useCreateTimeEntryMutation,
  useProjectsQuery,
  useTagsQuery,
  useTasksQuery,
  useUpdateTimeEntryMutation,
} from "../../shared/query/web-shell.ts";
import { useSession } from "../../shared/session/session-context.tsx";
import {
  type MobileActiveTask,
  MobileEntryProjectPicker,
  MobileEntryTagPicker,
} from "./MobileTimeEntryPickers.tsx";
import { MobileTimeEntryTimeSection } from "./MobileTimeEntryTimeSection.tsx";
import { MobileStartLink } from "./MobileStartLink.tsx";
import { MobileEntryActions, MobileEntrySheet } from "./MobileEntryActions.tsx";
import type { DraftDetails } from "./MobileTimerDraft.tsx";

type MobileTimeEntryEditorProps = {
  entry: Entry;
  originalEntry?: Entry;
  mode?: "create" | "edit" | "actions";
  lastStop?: string;
  onClose: () => void;
};
const chip =
  "inline-flex min-h-11 min-w-0 max-w-full items-center gap-1.5 rounded-lg border border-[var(--track-border)] px-2.5 text-sm aria-checked:bg-[var(--track-accent-tint)] aria-checked:text-[var(--track-text-accent)] aria-pressed:bg-[var(--track-accent-tint)] aria-pressed:text-[var(--track-text-accent)]";

export function MobileTimeEntryEditor({
  entry,
  originalEntry = entry,
  mode = "edit",
  onClose,
  lastStop,
}: MobileTimeEntryEditorProps) {
  const { t } = useTranslation("mobile");
  const { t: toastT } = useTranslation("toast");
  const session = useSession();
  const { durationFormat } = useUserPreferences();
  const timezone = session.user.timezone ?? "UTC";
  const workspaceId =
    originalEntry.workspace_id ?? originalEntry.wid ?? session.currentWorkspace.id;
  const update = useUpdateTimeEntryMutation();
  const create = useCreateTimeEntryMutation(workspaceId);
  const projects = normalizeProjects(useProjectsQuery(workspaceId).data);
  const tags = normalizeTags(useTagsQuery(workspaceId).data);
  const tasks = (useTasksQuery(workspaceId).data?.data ?? []).filter(
    (task): task is typeof task & MobileActiveTask =>
      task.id != null && task.name != null && task.project_id != null && task.active !== false,
  );
  const [view, setView] = useState(mode);
  const [description, setDescription] = useState(entry.description ?? "");
  const [details, change] = useState<DraftDetails>({
    projectId: resolveTimeEntryProjectId(entry),
    taskId: entry.task_id ?? entry.tid ?? null,
    tagIds: entry.tag_ids ?? [],
    billable: entry.billable ?? false,
    start: entry.start,
    stop: entry.stop ?? undefined,
  });
  const [picker, setPicker] = useState<"project" | "tag" | null>(null);
  const { start, stop, projectId, taskId, tagIds, billable } = details;
  const project = projects.find((p) => p.id === projectId);
  const task = tasks.find((item) => item.id === taskId);
  const tagNames = tagIds.map((id) => tags.find((tag) => tag.id === id)?.name ?? id).join(", ");
  const duration = Math.round(
    ((stop ? Date.parse(stop) : Date.now()) - Date.parse(start ?? "")) / 1000,
  );
  const creating = view === "create";
  const invalid =
    !Number.isFinite(duration) || (creating ? !stop || duration <= 0 : !!stop && duration < 0);
  const busy = update.isPending || create.isPending;
  const values = {
    ...details,
    description: description.trim(),
    projectColor: project?.color ?? null,
    projectName: project?.name ?? null,
  };
  function save() {
    if (invalid || busy || !start) return;
    if (creating) {
      if (!stop) return;
      void create
        .mutateAsync({ ...details, description: values.description, start, stop, duration })
        .then(onClose)
        .catch(() => toast.error(toastT("failedToSaveTimeEntry")));
      return;
    }
    if (!originalEntry.id) return;
    onClose();
    void update
      .mutateAsync({ request: values, timeEntryId: originalEntry.id, workspaceId })
      .catch(() => toast.error(toastT("failedToSaveTimeEntry")));
  }
  const actions =
    !creating && originalEntry.id ? (
      <MobileEntryActions
        values={values}
        workspaceId={workspaceId}
        id={originalEntry.id}
        timezone={timezone}
        duplicate={() => setView("create")}
        close={onClose}
        onFavorite={view === "actions" ? onClose : undefined}
      />
    ) : null;
  if (view === "actions")
    return (
      <MobileEntrySheet title={description || t("noDescription")} close={onClose}>
        <button
          type="button"
          className="min-h-12 rounded-xl bg-[var(--track-panel)] text-sm font-medium"
          onClick={() => setView("edit")}
        >
          {t("editEntry")}
        </button>
        {actions}
      </MobileEntrySheet>
    );
  const title = creating ? t("createEntry") : t("editEntry");
  return (
    <div
      aria-label={title}
      aria-modal="true"
      className="visual-viewport-frame safe-area-x z-50 flex flex-col bg-[var(--track-surface)] pb-[env(safe-area-inset-bottom)] text-[var(--track-text)] keyboard-open:pb-0"
      data-testid="mobile-time-entry-editor"
      role="dialog"
      style={{ paddingTop: "env(safe-area-inset-top)" }}
    >
      {picker === "project" ? (
        <MobileEntryProjectPicker
          onClose={() => setPicker(null)}
          onSelectProject={(projectId, taskId) => change({ ...details, projectId, taskId })}
          projectId={projectId}
          projects={projects}
          tasks={tasks}
        />
      ) : null}
      {picker === "tag" ? (
        <MobileEntryTagPicker
          onClose={() => setPicker(null)}
          onToggleTag={(id) =>
            change({
              ...details,
              tagIds: tagIds.includes(id) ? tagIds.filter((item) => item !== id) : [...tagIds, id],
            })
          }
          tagIds={tagIds}
          tags={tags}
        />
      ) : null}
      <div className="flex min-h-13 shrink-0 items-center justify-between gap-1 border-b border-[var(--track-border)] px-2 text-sm">
        <button
          type="button"
          className="min-h-11 px-2 text-[var(--track-text-muted)]"
          aria-label={t("cancelEditing")}
          onClick={onClose}
        >
          {t("cancel")}
        </button>
        <span className="text-center font-semibold">
          {title}
          {!stop ? " · " + t("running") : ""}
        </span>
        <button
          type="button"
          aria-label={t("saveChanges")}
          className="min-h-11 px-2 font-semibold text-[var(--track-text-accent)] disabled:opacity-50"
          disabled={busy || invalid}
          onClick={save}
        >
          {busy ? t("saving") : t("save")}
        </button>
      </div>
      <div key={view} className="min-h-0 flex-1 overflow-y-auto overscroll-contain p-3">
        <p className="px-1 text-2xl font-bold tabular-nums">
          {formatClockDuration(Math.max(0, duration), durationFormat)}
        </p>
        <input
          aria-label={t("timeEntryDescription")}
          className="mb-2 w-full border-b border-[var(--track-border)] bg-transparent px-1 py-3 text-base placeholder-[var(--track-text-muted)]"
          enterKeyHint="done"
          onChange={(e) => setDescription(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter") e.currentTarget.blur();
          }}
          placeholder={t("whatAreYouWorkingOn")}
          value={description}
        />
        <div className="flex flex-wrap gap-2">
          <button
            type="button"
            className={chip}
            data-testid="mobile-project-trigger"
            aria-pressed={!!project}
            onClick={() => setPicker("project")}
          >
            {project ? (
              <span
                className="size-2 shrink-0 rounded-full"
                style={{ backgroundColor: project.color ?? "var(--track-text-muted)" }}
              />
            ) : (
              <AtSign size={16} />
            )}
            <span className="truncate">
              {project?.name ?? t("noProject")}
              {task ? " | " + task.name : ""}
            </span>
          </button>
          <button
            type="button"
            className={chip}
            data-testid="mobile-tag-trigger"
            aria-pressed={!!tagIds.length}
            onClick={() => setPicker("tag")}
          >
            <Hash size={16} />
            <span className="truncate">{tagNames || t("noTags")}</span>
          </button>
          <button
            type="button"
            className={chip}
            role="switch"
            aria-checked={billable}
            aria-label={t("billable")}
            onClick={() => change({ ...details, billable: !billable })}
          >
            <DollarSign size={16} />
            {t("billable")}
          </button>
        </div>
        <MobileTimeEntryTimeSection
          {...{ details, change, duration, invalid, timezone, lastStop }}
        />
        <MobileStartLink {...{ description, projectId, taskId, tagIds, billable }} />
        <div className="flex flex-col gap-2 py-4">{actions}</div>
      </div>
    </div>
  );
}
