import { useTranslation } from "react-i18next";
import { type ReactElement, useState } from "react";
import { toast } from "sonner";

import { GoalItem } from "../../features/tracking/GoalsFavoritesSidebar.tsx";
import {
  buildEntryGroups,
  formatClockDuration,
  formatGroupLabel,
} from "../../features/tracking/overview-data.ts";
import type {
  GithubComTogglTogglApiInternalModelsTimeEntry,
  ModelsFavorite,
} from "../../shared/api/generated/public-track/types.gen.ts";
import { useUserPreferences } from "../../shared/query/useUserPreferences.ts";
import {
  useFavoritesQuery,
  useGoalsQuery,
  useStartTimeEntryMutation,
} from "../../shared/query/web-shell.ts";
import { PlayIcon } from "../../shared/ui/icons.tsx";
import {
  useAutoStartFromParams,
  type StartParams,
} from "../../features/tracking/useAutoStartFromParams.ts";
import { useTimerComposer } from "../../features/tracking/useTimerComposer.ts";
import { useWorkspaceData } from "../../features/tracking/useWorkspaceData.ts";
import { useTimeEntryViews } from "../../features/tracking/useTimeEntryViews.ts";
import { MobileTimeEntryEditor } from "./MobileTimeEntryEditor.tsx";
import { MobileTimeEntryRow } from "./MobileTimeEntryRow.tsx";

export function MobileTimerPage({ startParams }: { startParams?: StartParams }): ReactElement {
  const { t } = useTranslation("mobile");
  const { t: toastT } = useTranslation("toast");
  const { workspaceId, timezone } = useWorkspaceData();
  const composer = useTimerComposer();
  useAutoStartFromParams(composer, startParams);
  const views = useTimeEntryViews({
    workspaceId,
    timezone,
    showAllEntries: false,
    rangeMode: "rolling",
  });
  const groups = views.groupedEntries.some((group) =>
    group.entries.some((entry) => entry._groupEntries),
  )
    ? buildEntryGroups(views.visibleEntries, timezone)
    : views.groupedEntries;
  const [editingEntry, setEditingEntry] = useState<{
    entry: GithubComTogglTogglApiInternalModelsTimeEntry;
    mode: "edit" | "actions";
  } | null>(null);
  const [view, setView] = useState<"list" | "recent">("list");
  const activeQuery =
    view === "list" ? views.timeEntriesQuery : views.recentTimeEntrySuggestionsQuery;
  const favoritesQuery = useFavoritesQuery(workspaceId);
  const goalsQuery = useGoalsQuery(workspaceId, true);
  const favorites = Array.isArray(favoritesQuery.data) ? favoritesQuery.data : [];
  const goals = Array.isArray(goalsQuery.data) ? goalsQuery.data : [];
  const startMutation = useStartTimeEntryMutation(workspaceId);

  function handleStartFavorite(fav: ModelsFavorite) {
    void startMutation
      .mutateAsync({
        billable: fav.billable,
        description: fav.description ?? "",
        projectColor: fav.project_color ?? null,
        projectId: fav.project_id ?? null,
        projectName: fav.project_name ?? null,
        start: new Date().toISOString(),
        tagIds: fav.tag_ids ?? [],
        taskId: fav.task_id ?? null,
      })
      .catch(() => toast.error(toastT("failedToSaveTimeEntry")));
  }

  return (
    <div className="flex flex-col gap-2 pb-4" data-testid="mobile-timer-page">
      {editingEntry ? (
        <MobileTimeEntryEditor
          {...editingEntry}
          lastStop={
            views.visibleEntries.find(
              (item) =>
                item.id !== editingEntry.entry.id &&
                item.stop &&
                Date.parse(item.stop) <= Date.parse(editingEntry.entry.start ?? ""),
            )?.stop ?? undefined
          }
          onClose={() => setEditingEntry(null)}
        />
      ) : null}
      <div
        className="mx-3 flex rounded-xl bg-[var(--track-border)] p-1"
        role="group"
        aria-label={t("timer")}
      >
        {(["list", "recent"] as const).map((mode) => (
          <button
            key={mode}
            type="button"
            aria-pressed={view === mode}
            className="min-h-9 flex-1 rounded-lg text-sm font-medium text-[var(--track-text-muted)] aria-pressed:bg-[var(--track-panel)] aria-pressed:text-[var(--track-text)] aria-pressed:shadow-sm"
            onClick={() => setView(mode)}
          >
            {t(mode)}
          </button>
        ))}
      </div>
      {goals.length > 0 ? (
        <section>
          <SectionHeader title={t("goals")} />
          <div className="flex flex-col gap-0.5 px-2">
            {goals.map((goal) => (
              <GoalItem key={goal.goal_id} goal={goal} />
            ))}
          </div>
        </section>
      ) : null}

      {favorites.length > 0 ? (
        <section>
          <SectionHeader title={t("favorites")} />
          <div className="flex flex-col">
            {favorites.map((fav) => (
              <FavoriteRow key={fav.favorite_id} favorite={fav} onStart={handleStartFavorite} />
            ))}
          </div>
        </section>
      ) : null}

      {view === "recent" && views.recentWorkspaceEntries.length > 0 ? (
        <section>
          <div className="flex flex-col">
            {views.recentWorkspaceEntries.slice(0, 10).map((entry, i) => (
              <MobileTimeEntryRow
                key={entry.id ?? i}
                entry={entry}
                onContinue={composer.handleContinueEntry}
                onEdit={(entry) => setEditingEntry({ entry, mode: "edit" })}
                onActions={(entry) => setEditingEntry({ entry, mode: "actions" })}
              />
            ))}
          </div>
        </section>
      ) : null}

      {view === "list" && groups.length > 0 ? (
        <section>
          {groups.map((group) => (
            <div key={group.key}>
              <GroupHeader
                dateKey={group.key}
                timezone={timezone}
                totalSeconds={group.totalSeconds}
              />
              <div className="flex flex-col">
                {group.entries.map((entry, i) => (
                  <MobileTimeEntryRow
                    key={entry.id ?? i}
                    entry={entry}
                    onContinue={composer.handleContinueEntry}
                    onEdit={(entry) => setEditingEntry({ entry, mode: "edit" })}
                    onActions={(entry) => setEditingEntry({ entry, mode: "actions" })}
                  />
                ))}
              </div>
            </div>
          ))}
        </section>
      ) : null}

      {/* Loading skeleton — only shown before first response, so returning
          users (cached data) skip straight to content. */}
      {activeQuery.isPending &&
      !activeQuery.data &&
      goals.length === 0 &&
      favorites.length === 0 ? (
        <div className="flex flex-col gap-3 px-4 py-4" data-testid="mobile-timer-loading">
          {Array.from({ length: 4 }).map((_, i) => (
            <div key={i} className="flex items-center gap-3">
              <div className="size-8 shrink-0 animate-pulse rounded-full bg-white/5" />
              <div className="min-w-0 flex-1 space-y-1.5">
                <div className="h-3 w-2/3 animate-pulse rounded bg-white/5" />
                <div className="h-2.5 w-1/3 animate-pulse rounded bg-white/5" />
              </div>
              <div className="h-3 w-10 animate-pulse rounded bg-white/5" />
            </div>
          ))}
        </div>
      ) : null}

      {activeQuery.isError ? (
        <button
          type="button"
          className="mx-auto min-h-11 px-4 text-sm text-[var(--track-text-accent)]"
          onClick={() => void activeQuery.refetch()}
        >
          {t("syncRetry")}
        </button>
      ) : null}
      {/* Empty state */}
      {(view === "list" ? groups.length === 0 : views.recentWorkspaceEntries.length === 0) &&
      activeQuery.isSuccess ? (
        <div
          className="flex flex-col items-center gap-3 px-4 py-16 text-center"
          data-testid="mobile-timer-empty-state"
        >
          <div className="flex size-14 items-center justify-center rounded-full border border-[var(--track-border)] bg-[var(--track-accent)]/10 text-[var(--track-accent)]">
            <PlayIcon className="size-6" />
          </div>
          <p className="text-[14px] font-medium text-[var(--track-text-muted)]">
            {t("noRecentEntries")}
          </p>
        </div>
      ) : null}
    </div>
  );
}

function SectionHeader({ title }: { title: string }): ReactElement {
  return (
    <h2 className="sticky top-0 z-[1] bg-[var(--track-surface)]/95 px-4 pb-1 pt-3 text-[11px] font-semibold uppercase tracking-wider text-[var(--track-text-muted)] backdrop-blur-sm">
      {title}
    </h2>
  );
}

function GroupHeader({
  dateKey,
  timezone,
  totalSeconds,
}: {
  dateKey: string;
  timezone: string;
  totalSeconds: number;
}): ReactElement {
  const { durationFormat } = useUserPreferences();
  const { t, i18n } = useTranslation("tracking");
  const label = formatGroupLabel(dateKey, timezone);
  return (
    <div className="flex items-center justify-between px-4 py-2">
      <span className="text-sm font-semibold">
        {label === "Today"
          ? t("today")
          : label === "Yesterday"
            ? t("yesterday")
            : new Date(dateKey).toLocaleDateString(i18n.language, {
                weekday: "short",
                month: "short",
                day: "numeric",
                timeZone: "UTC",
              })}
      </span>
      <span className="text-xs font-semibold tabular-nums">
        {formatClockDuration(totalSeconds, durationFormat)}
      </span>
    </div>
  );
}

function FavoriteRow({
  favorite,
  onStart,
}: {
  favorite: ModelsFavorite;
  onStart: (fav: ModelsFavorite) => void;
}): ReactElement {
  const { t } = useTranslation("mobile");
  const label = favorite.description?.trim() || favorite.project_name || t("untitled");
  const projectColor = favorite.project_color;

  return (
    <div className="flex items-center gap-3 px-4 py-2.5">
      <button
        aria-label={t("startFavorite", { label })}
        className="flex size-9 shrink-0 items-center justify-center rounded-full border border-[var(--track-border)] text-[var(--track-text-muted)] transition hover:border-[var(--track-accent)] hover:text-[var(--track-accent)] active:scale-90 active:border-[var(--track-accent)] active:text-[var(--track-accent)]"
        onClick={() => onStart(favorite)}
        type="button"
      >
        <PlayIcon className="size-3.5" />
      </button>
      <div className="min-w-0 flex-1">
        <p className="truncate text-[13px] text-white">{label}</p>
        {favorite.project_name && favorite.description?.trim() ? (
          <p className="flex items-center gap-1 truncate text-[11px] text-[var(--track-text-muted)]">
            {projectColor ? (
              <span
                className="inline-block size-[6px] shrink-0 rounded-full"
                style={{ backgroundColor: projectColor }}
              />
            ) : null}
            {favorite.project_name}
          </p>
        ) : null}
      </div>
    </div>
  );
}
