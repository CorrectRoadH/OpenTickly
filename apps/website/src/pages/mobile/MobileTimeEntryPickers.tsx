import { type ReactElement } from "react";
import { useTranslation } from "react-i18next";
import { Check } from "lucide-react";

import type { GithubComTogglTogglApiInternalModelsProject } from "../../shared/api/generated/public-track/types.gen.ts";
import { PinIcon } from "../../shared/ui/icons.tsx";
import { MobilePickerOverlay } from "./MobilePickerOverlay.tsx";

export type MobileActiveTask = {
  id: number;
  name: string;
  project_id: number;
};

type MobileEntryProjectPickerProps = {
  onCreate?: (name: string) => void;
  onClose: () => void;
  onSelectProject: (projectId: number | null, taskId: number | null) => void;
  projectId: number | null;
  projects: GithubComTogglTogglApiInternalModelsProject[];
  tasks: MobileActiveTask[];
};

export function MobileEntryProjectPicker({
  onCreate,
  onClose,
  onSelectProject,
  projectId,
  projects,
  tasks,
}: MobileEntryProjectPickerProps): ReactElement {
  const { t } = useTranslation(["mobile", "tracking", "projects"]);

  return (
    <MobilePickerOverlay
      onClose={onClose}
      searchPlaceholder={t("tracking:searchByProjectTaskOrClient")}
      testId="mobile-project-picker"
      title={t("project")}
    >
      {(search) => {
        const query = search.trim().toLowerCase();
        const active = projects.filter((p) => p.active !== false);
        const filteredTasks = query
          ? tasks.filter(
              (task) =>
                task.name.toLowerCase().includes(query) &&
                projects.some((project) => project.id === task.project_id),
            )
          : [];
        const filtered = query
          ? active.filter((p) => {
              const haystack = `${p.name} ${p.client_name ?? ""}`.toLowerCase();
              return haystack.includes(query);
            })
          : active;
        return (
          <>
            {query ? null : (
              <button
                className="flex min-h-11 w-full items-center gap-3 px-4 py-3 text-left transition active:bg-white/4"
                onClick={() => {
                  onSelectProject(null, null);
                  onClose();
                }}
                type="button"
              >
                <span className="size-2.5 shrink-0 rounded-full bg-[var(--track-text-muted)]" />
                <span className="text-[14px] text-[var(--track-text-muted)]">{t("noProject")}</span>
              </button>
            )}
            {onCreate && query && !projects.some((p) => p.name?.toLowerCase() === query) ? (
              <button
                type="button"
                className="min-h-12 w-full break-words px-4 text-left text-sm text-[var(--track-text-accent)]"
                onClick={() => onCreate(search.trim())}
              >
                + {t("projects:createProject")} · {t("projects:private")} · {search.trim()}
              </button>
            ) : null}
            {!onCreate && query && filtered.length === 0 && filteredTasks.length === 0 ? (
              <p className="px-4 py-8 text-center text-[13px] text-[var(--track-text-muted)]">
                {t("noMatches", { query: search.trim() })}
              </p>
            ) : null}
            {filteredTasks.map((task) => {
              const taskProject = projects.find((project) => project.id === task.project_id);
              if (!taskProject) return null;
              return (
                <button
                  className="flex min-h-11 w-full items-center gap-3 px-4 py-3 text-left transition active:bg-white/4"
                  key={`task-${task.id}`}
                  onClick={() => {
                    onSelectProject(task.project_id, task.id);
                    onClose();
                  }}
                  type="button"
                >
                  <span
                    className="size-2.5 shrink-0 rounded-full"
                    style={{
                      backgroundColor: taskProject.color ?? "var(--track-text-muted)",
                    }}
                  />
                  <div className="min-w-0 flex-1">
                    <span className="block truncate text-[14px] text-white">
                      {taskProject.name}
                    </span>
                    <span className="block truncate text-[12px] text-[var(--track-text-muted)]">
                      {task.name}
                    </span>
                  </div>
                </button>
              );
            })}
            {filtered.map((p) => (
              <button
                className={`flex min-h-11 w-full items-center gap-3 px-4 py-3 text-left transition active:bg-white/4 ${
                  p.id === projectId ? "bg-white/4" : ""
                }`}
                key={p.id}
                onClick={() => {
                  onSelectProject(p.id ?? null, null);
                  onClose();
                }}
                type="button"
              >
                <span
                  className="size-2.5 shrink-0 rounded-full"
                  style={{ backgroundColor: p.color ?? "var(--track-text-muted)" }}
                />
                <div className="min-w-0 flex-1">
                  <span className="truncate text-[14px] text-white">{p.name}</span>
                  {p.client_name ? (
                    <span className="ml-2 text-[12px] text-[var(--track-text-muted)]">
                      {p.client_name}
                    </span>
                  ) : null}
                </div>
                {p.pinned ? (
                  <span
                    className="flex shrink-0 items-center text-[var(--track-text-muted)]"
                    data-testid="pin-icon"
                  >
                    <PinIcon className="size-3.5" />
                  </span>
                ) : null}
                {p.id === projectId ? (
                  <Check className="size-4 shrink-0 text-[var(--track-accent)]" />
                ) : null}
              </button>
            ))}
          </>
        );
      }}
    </MobilePickerOverlay>
  );
}

type MobileEntryTagPickerProps = {
  onCreate?: (name: string) => void;
  onClose: () => void;
  onToggleTag: (tagId: number) => void;
  tagIds: number[];
  tags: { id: number; name: string }[];
};

export function MobileEntryTagPicker({
  onCreate,
  onClose,
  onToggleTag,
  tagIds,
  tags,
}: MobileEntryTagPickerProps): ReactElement {
  const { t } = useTranslation(["mobile", "tracking"]);

  return (
    <MobilePickerOverlay onClose={onClose} testId="mobile-tag-picker" title={t("tags")}>
      {(search) => {
        const query = search.trim().toLowerCase();
        const filtered = tags
          .filter((tag): tag is typeof tag & { id: number } => typeof tag.id === "number")
          .filter((tag) => !query || (tag.name ?? "").toLowerCase().includes(query));
        return (
          <>
            {onCreate && query && !tags.some((tag) => tag.name.toLowerCase() === query) ? (
              <button
                type="button"
                className="min-h-12 w-full break-words px-4 text-left text-sm text-[var(--track-text-accent)]"
                onClick={() => onCreate(search.trim())}
              >
                + {t("tracking:createTagNamed", { name: search.trim() })}
              </button>
            ) : null}
            {!(onCreate && query) && filtered.length === 0 ? (
              <p className="px-4 py-8 text-center text-[13px] text-[var(--track-text-muted)]">
                {query ? t("noMatches", { query: search.trim() }) : t("noTagsYet")}
              </p>
            ) : null}
            {filtered.map((tag) => {
              const active = tagIds.includes(tag.id);
              return (
                <button
                  className={`flex min-h-11 w-full items-center gap-3 px-4 py-3 text-left transition active:bg-white/4 ${
                    active ? "bg-white/4" : ""
                  }`}
                  key={tag.id}
                  onClick={() => onToggleTag(tag.id)}
                  type="button"
                >
                  <span
                    className={`flex size-5 items-center justify-center rounded border transition ${
                      active
                        ? "border-[var(--track-accent)] bg-[var(--track-accent)]"
                        : "border-[var(--track-border)]"
                    }`}
                  >
                    {active ? <Check className="size-3.5 text-black" strokeWidth={2.5} /> : null}
                  </span>
                  <span className="truncate text-[14px] text-white">{tag.name}</span>
                </button>
              );
            })}
          </>
        );
      }}
    </MobilePickerOverlay>
  );
}
