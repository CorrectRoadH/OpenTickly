import { MobileStartLink } from "./MobileStartLink.tsx";
import { type Ref, useImperativeHandle, useState } from "react";
import { useTranslation } from "react-i18next";
import { AtSign, Hash, DollarSign, Check, X } from "lucide-react";
import { toast } from "sonner";
import type { GithubComTogglTogglApiInternalModelsTimeEntry as Entry } from "../../shared/api/generated/public-track/types.gen.ts";
import {
  useProjectsQuery,
  useTasksQuery,
  useTagsQuery,
  useCreateTagMutation,
  useCreateProjectMutation,
} from "../../shared/query/web-shell.ts";
import { useSession } from "../../shared/session/session-context.tsx";
import { useUserPreferences } from "../../shared/query/useUserPreferences.ts";
import { resolveProjectColorValue } from "../../shared/lib/project-colors.ts";
import { normalizeProjects, normalizeTags } from "../../features/tracking/useWorkspaceData.ts";
import { resolveTimeEntryProjectId } from "../../features/tracking/time-entry-ids.ts";
import {
  useComposerShortcutMenu,
  type ComposerShortcutMenu,
} from "../../features/tracking/useComposerShortcutMenu.ts";
import { shortcutItemKey } from "../../features/tracking/composer-shortcut-menu.ts";
import {
  MobileEntryProjectPicker,
  MobileEntryTagPicker,
  type MobileActiveTask,
} from "./MobileTimeEntryPickers.tsx";
import { MobileDraftTime } from "./MobileDraftTime.tsx";
import type { DraftDetails } from "./MobileTimerDraft.tsx";

export type DraftControls = {
  handleKeyDown: ComposerShortcutMenu["handleKeyDown"];

  dismiss: () => boolean;
};
const chip =
  "inline-flex min-h-10 max-w-full items-center gap-1.5 rounded-lg border border-[var(--track-border)] px-2.5 text-sm aria-pressed:bg-[var(--track-accent-tint)] aria-pressed:text-[var(--track-text-accent)]";
export function MobileDraftFields({
  ref,
  setBusy,
  workspaceId,
  description,
  cursor,
  details,
  change,
  recent,
  lastStop,
  describe,
  duration,
  invalid,
}: {
  ref: Ref<DraftControls>;
  setBusy: (busy: boolean) => void;
  workspaceId: number;
  description: string;
  cursor: number;
  details: DraftDetails;
  change: (value: DraftDetails) => void;
  recent: Entry[];
  lastStop?: string;
  describe: (value: string) => void;
  duration: number;
  invalid: boolean;
}) {
  const { t } = useTranslation(["mobile", "tracking", "toast"]);
  const prefs = useUserPreferences();
  const timezone = useSession().user.timezone ?? "UTC";
  const projects = normalizeProjects(useProjectsQuery(workspaceId).data);
  const tags = normalizeTags(useTagsQuery(workspaceId).data);
  const tasks = (useTasksQuery(workspaceId).data?.data ?? []).filter(
    (task): task is typeof task & MobileActiveTask =>
      task.id != null && task.name != null && task.project_id != null && task.active !== false,
  );
  const createTag = useCreateTagMutation(workspaceId);
  const [picker, setPicker] = useState<"project" | "tag" | null>(null);
  const project = projects.find((item) => item.id === details.projectId);
  const task = tasks.find((item) => item.id === details.taskId);
  function select(projectId: number | null, taskId: number | null) {
    change({ ...details, projectId, taskId });
  }
  function toggle(id: number) {
    change({
      ...details,
      tagIds: details.tagIds.includes(id)
        ? details.tagIds.filter((value) => value !== id)
        : [...details.tagIds, id],
    });
  }
  const createProject = useCreateProjectMutation(workspaceId);
  async function create(kind: "tag" | "project", name: string, next?: string) {
    setBusy(true);
    try {
      if (kind === "project") {
        const project = await createProject.mutateAsync({ name, isPrivate: true });
        if (project.id == null) throw new Error("Missing project");
        select(project.id, null);
      } else {
        const data = await createTag.mutateAsync(name);
        const [tag] = normalizeTags(Array.isArray(data) ? data : [data]);
        if (!tag) throw new Error("Missing tag");
        toggle(tag.id);
      }
      setPicker(null);
      if (next != null) describe(next);
    } catch {
      toast.error(t("toast:unexpectedError"));
    } finally {
      setBusy(false);
    }
  }
  const menu = useComposerShortcutMenu({
    cursor,
    value: description,
    projectShortcutEnabled: prefs.projectShortcutEnabled,
    tagsShortcutEnabled: prefs.tagsShortcutEnabled,
    projects: projects.flatMap((p) =>
      p.id == null
        ? []
        : [{ id: p.id, name: p.name ?? "", active: p.active, color: resolveProjectColorValue(p) }],
    ),
    tags,
    selectedTagIds: details.tagIds,
    onSelect(item, next) {
      if (createTag.isPending) return;
      if (item.kind === "create-tag") {
        void create("tag", item.name, next);
        return;
      }
      if (item.kind === "project") select(item.id, null);
      else toggle(item.id);
      describe(next);
    },
  });
  useImperativeHandle(ref, () => ({
    handleKeyDown: menu.handleKeyDown,

    dismiss() {
      if (!picker) return false;
      setPicker(null);
      return true;
    },
  }));
  const query = description.trim().toLowerCase();
  const suggestions =
    details.projectId || details.tagIds.length || details.billable
      ? []
      : recent.filter((entry) => entry.description?.toLowerCase().includes(query)).slice(0, 5);
  return (
    <>
      {picker === "project" ? (
        <MobileEntryProjectPicker
          onCreate={(name) => create("project", name)}
          onClose={() => setPicker(null)}
          onSelectProject={select}
          projectId={details.projectId}
          projects={projects}
          tasks={tasks}
        />
      ) : null}
      {picker === "tag" ? (
        <MobileEntryTagPicker
          onCreate={(name) => create("tag", name)}
          onClose={() => setPicker(null)}
          onToggleTag={toggle}
          tagIds={details.tagIds}
          tags={tags}
        />
      ) : null}
      {menu.isOpen ? (
        <div className="mb-3 max-h-44 overflow-y-auto rounded-xl border border-[var(--track-border)] bg-[var(--track-panel)] shadow-md">
          {menu.items.map((item, index) => (
            <button
              type="button"
              className="flex min-h-11 w-full items-center gap-2 px-3 text-left text-sm aria-current:bg-[var(--track-accent-tint)]"
              key={shortcutItemKey(item)}
              aria-current={menu.activeIndex === index}
              onMouseDown={(e) => e.preventDefault()}
              onClick={() => menu.selectItem(index)}
            >
              {item.kind === "project" ? (
                <span className="size-2 shrink-0 rounded-full" style={{ background: item.color }} />
              ) : item.kind === "tag" && item.selected ? (
                <Check className="size-4" />
              ) : null}
              <span className="truncate">
                {item.kind === "create-tag"
                  ? t("tracking:createTagNamed", { name: item.name })
                  : item.label}
              </span>
            </button>
          ))}
        </div>
      ) : null}
      <div className="mt-2 flex flex-wrap gap-2">
        <button
          type="button"
          className={chip}
          aria-pressed={!!project}
          onClick={() => setPicker("project")}
        >
          {project ? (
            <span
              className="size-2 shrink-0 rounded-full"
              style={{ background: resolveProjectColorValue(project) }}
            />
          ) : (
            <AtSign className="size-4" />
          )}
          <span className="truncate">
            {project?.name ?? t("tracking:addProject")}
            {task ? " · " + task.name : ""}
          </span>
        </button>
        {details.tagIds.map((id) => (
          <button type="button" className={chip} aria-pressed key={id} onClick={() => toggle(id)}>
            <span className="truncate">{tags.find((tag) => tag.id === id)?.name ?? id}</span>
            <X className="size-4 shrink-0" />
          </button>
        ))}
        <button type="button" className={chip} onClick={() => setPicker("tag")}>
          <Hash className="size-4" />
          <span>{t("tracking:addTags")}</span>
        </button>
        <button
          type="button"
          className={chip}
          aria-pressed={details.billable}
          onClick={() => change({ ...details, billable: !details.billable })}
        >
          <DollarSign className="size-4" />
          <span>{t("tracking:billable")}</span>
        </button>
      </div>
      {!menu.isOpen && suggestions.length ? (
        <div className="mt-5">
          <h3 className="mb-1 text-xs font-semibold uppercase tracking-wide text-[var(--track-text-muted)]">
            {t("recent")}
          </h3>
          {suggestions.map((entry) => (
            <button
              type="button"
              className="flex min-h-12 w-full items-center justify-between gap-2 border-b border-[var(--track-border)] text-left text-sm"
              key={entry.id}
              onClick={() => {
                change({
                  ...details,
                  projectId: resolveTimeEntryProjectId(entry),
                  taskId: entry.task_id ?? entry.tid ?? null,
                  tagIds: entry.tag_ids ?? [],
                  billable: entry.billable ?? false,
                });
                describe(entry.description ?? "");
              }}
            >
              <span className="truncate">{entry.description}</span>
              <span className="max-w-[45%] truncate text-xs text-[var(--track-text-muted)]">
                {entry.project_name}
              </span>
            </button>
          ))}
        </div>
      ) : null}
      <MobileDraftTime
        lastStop={lastStop}
        details={details}
        change={change}
        timezone={timezone}
        duration={duration}
        invalid={invalid}
      />
      <MobileStartLink description={description} {...details} />
    </>
  );
}
