import { useTranslation } from "react-i18next";
import { type ReactElement, useState } from "react";
import { toast } from "sonner";

import { LiveDuration } from "../../features/tracking/LiveDuration.tsx";
import { resolveTimeEntryProjectId } from "../../features/tracking/time-entry-ids.ts";
import { getRecentTimeEntryRange } from "../../features/tracking/resolve-query-range.ts";
import type { GithubComTogglTogglApiInternalModelsTimeEntry } from "../../shared/api/generated/public-track/types.gen.ts";
import {
  useStartTimeEntryMutation,
  useStopTimeEntryMutation,
  useTimeEntriesQuery,
} from "../../shared/query/web-shell.ts";
import { PlayIcon } from "../../shared/ui/icons.tsx";
import { TimerActionButton } from "../../shared/ui/TimerActionButton.tsx";
import { MobileTimerDraft } from "./MobileTimerDraft.tsx";
import { MobileTimeEntryEditor } from "./MobileTimeEntryEditor.tsx";

type MobileTimerComposerProps = {
  runningEntry: GithubComTogglTogglApiInternalModelsTimeEntry | null | undefined;
  userId?: number;
  workspaceId: number;
  onDraftOpen?: (open: boolean) => void;
};

export function MobileTimerComposer({
  runningEntry,
  onDraftOpen,
  userId,
  workspaceId,
}: MobileTimerComposerProps): ReactElement {
  const { t } = useTranslation("mobile");
  const { t: toastT } = useTranslation("toast");
  const startMutation = useStartTimeEntryMutation(workspaceId);
  const stopMutation = useStopTimeEntryMutation();
  const recentEntriesQuery = useTimeEntriesQuery({
    ...getRecentTimeEntryRange(7),
    workspaceId,
  });

  const [editingEntry, setEditingEntry] =
    useState<GithubComTogglTogglApiInternalModelsTimeEntry | null>(null);

  const now = Date.now();
  const stopped = (recentEntriesQuery.data ?? [])
    .filter((entry) => {
      const id = entry.workspace_id ?? entry.wid;
      return (id == null || id === workspaceId) && entry.stop;
    })
    .sort((a, b) => Date.parse(b.stop!) - Date.parse(a.stop!));
  const recentStoppedEntries = (() => {
    const seen = new Set<string>();
    return stopped
      .filter((entry) => entry.description?.trim())
      .filter((entry) => {
        const key = `${entry.description?.trim()}::${resolveTimeEntryProjectId(entry)}`;
        if (seen.has(key)) return false;
        seen.add(key);
        return true;
      });
  })();

  function reportFailure() {
    toast.error(toastT("failedToSaveTimeEntry"));
  }

  function handleStop() {
    if (!runningEntry?.id || stopMutation.isPending) return;
    void stopMutation
      .mutateAsync({ workspaceId, timeEntryId: runningEntry.id })
      .catch(reportFailure);
  }

  function handleContinue(entry: GithubComTogglTogglApiInternalModelsTimeEntry) {
    if (startMutation.isPending) return;
    void startMutation
      .mutateAsync({
        billable: entry.billable,
        description: (entry.description ?? "").trim(),
        projectColor: entry.project_color ?? null,
        projectId: resolveTimeEntryProjectId(entry),
        projectName: entry.project_name ?? null,
        start: new Date().toISOString(),
        tagIds: entry.tag_ids ?? [],
        tagNames: entry.tags ?? [],
        taskId: entry.task_id ?? entry.tid ?? null,
      })
      .catch(reportFailure);
  }

  return (
    <div
      className="shrink-0 rounded-t-2xl border-t border-[var(--track-border)] bg-[var(--track-panel)] px-4 pb-1 pt-3 shadow-[0_-4px_16px_rgba(0,0,0,0.06)]"
      data-testid="mobile-composer-bar"
    >
      {editingEntry ? (
        <MobileTimeEntryEditor entry={editingEntry} onClose={() => setEditingEntry(null)} />
      ) : null}
      {runningEntry && !startMutation.isPending ? (
        <div className="flex items-center gap-3">
          <button
            className="min-w-0 flex-1 rounded-[6px] text-left transition active:opacity-70"
            onClick={() => setEditingEntry(runningEntry)}
            type="button"
          >
            <p className="truncate text-sm font-medium text-white">
              {runningEntry.description || t("noDescription")}
            </p>
            {runningEntry.project_name || runningEntry.tags?.length ? (
              <p className="flex items-center gap-1 truncate text-[11px] text-[var(--track-text-muted)]">
                {runningEntry.project_name ? (
                  <>
                    <span
                      className="inline-block size-[6px] shrink-0 rounded-full"
                      style={{
                        backgroundColor: runningEntry.project_color ?? "var(--track-text-muted)",
                      }}
                    />
                    <span className="truncate">{runningEntry.project_name}</span>
                  </>
                ) : null}
                {runningEntry.tags?.length ? (
                  <>
                    {runningEntry.project_name ? <span>·</span> : null}
                    <span className="truncate">{runningEntry.tags.join(", ")}</span>
                  </>
                ) : null}
              </p>
            ) : null}
            <LiveDuration
              className="text-lg font-semibold tabular-nums text-[var(--track-text-accent)]"
              entry={runningEntry}
            />
          </button>
          <TimerActionButton
            disabled={stopMutation.isPending}
            isRunning
            onClick={handleStop}
            size="md"
          />
        </div>
      ) : (
        <MobileTimerDraft
          key={String(userId) + ":" + workspaceId}
          owner={userId ? userId + ":" + workspaceId : ""}
          onDraftOpen={onDraftOpen}
          workspaceId={workspaceId}
          lastStop={stopped.find((entry) => Date.parse(entry.stop!) <= now)?.stop}
          recent={recentStoppedEntries}
          start={startMutation}
          onError={reportFailure}
        >
          {recentStoppedEntries.length > 0 ? (
            <div
              className="-mx-4 flex items-center gap-2 overflow-x-auto [@media(max-height:480px)]:mr-0 [@media(max-height:480px)]:max-w-[40%] px-4 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden"
              style={{
                maskImage:
                  "linear-gradient(to right, transparent 0, black 16px, black calc(100% - 24px), transparent 100%)",
              }}
            >
              {recentStoppedEntries.slice(0, 3).map((entry) => (
                <button
                  aria-label={t("continueEntry", { description: entry.description })}
                  className="flex shrink-0 items-center gap-1.5 rounded-full border border-[var(--track-border)] px-3 py-1.5 text-left transition active:scale-95 active:bg-white/5 disabled:opacity-70"
                  disabled={startMutation.isPending}
                  key={entry.id}
                  onClick={() => handleContinue(entry)}
                  type="button"
                >
                  <PlayIcon className="size-3 shrink-0 text-[var(--track-text-muted)]" />
                  {entry.project_color ? (
                    <span
                      className="inline-block size-[6px] shrink-0 rounded-full"
                      style={{ backgroundColor: entry.project_color }}
                    />
                  ) : null}
                  <span className="max-w-[120px] truncate text-[12px] text-white">
                    {entry.description}
                  </span>
                </button>
              ))}
            </div>
          ) : null}
        </MobileTimerDraft>
      )}
    </div>
  );
}
