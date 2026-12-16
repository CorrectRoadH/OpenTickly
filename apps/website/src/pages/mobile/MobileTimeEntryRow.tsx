import type { ReactElement } from "react";
import { useTranslation } from "react-i18next";

import type { GithubComTogglTogglApiInternalModelsTimeEntry } from "../../shared/api/generated/public-track/types.gen.ts";
import { LiveDuration } from "../../features/tracking/LiveDuration.tsx";
import {
  formatClockDuration,
  resolveEntryColor,
  resolveEntryDurationSeconds,
} from "../../features/tracking/overview-data.ts";
import { useUserPreferences } from "../../shared/query/useUserPreferences.ts";
import { PlayIcon, TagsIcon } from "../../shared/ui/icons.tsx";

function isRunning(entry: GithubComTogglTogglApiInternalModelsTimeEntry): boolean {
  return !entry.stop && typeof entry.duration === "number" && entry.duration < 0;
}

type MobileTimeEntryRowProps = {
  entry: GithubComTogglTogglApiInternalModelsTimeEntry;
  onContinue: (entry: GithubComTogglTogglApiInternalModelsTimeEntry) => void;
  onEdit?: (entry: GithubComTogglTogglApiInternalModelsTimeEntry) => void;
};

export function MobileTimeEntryRow({
  entry,
  onContinue,
  onEdit,
}: MobileTimeEntryRowProps): ReactElement {
  const { t } = useTranslation("mobile");
  const { durationFormat } = useUserPreferences();
  const color = resolveEntryColor(entry);
  const description = entry.description?.trim() || t("noDescription");
  const projectName = entry.project_name?.trim();
  const tagNames = entry.tags ?? [];
  const hasTags = tagNames.length > 0;

  return (
    <div className="mx-2 mb-1.5 flex items-stretch gap-2 rounded-xl border border-[var(--track-border)] bg-[var(--track-panel)] pl-3 pr-2 pt-2 shadow-sm">
      <button
        aria-label={t("editTimeEntry", { description })}
        className="flex min-h-11 min-w-0 flex-1 flex-col items-stretch gap-1 pb-2 text-left active:opacity-70"
        onClick={() => onEdit?.(entry)}
        type="button"
      >
        <p className="truncate text-sm font-medium">{description}</p>
        {projectName ? (
          <span className="flex items-center gap-1.5 text-xs text-[var(--track-text-muted)]">
            <span className="size-2 shrink-0 rounded-full" style={{ backgroundColor: color }} />
            <span className="truncate">{projectName}</span>
          </span>
        ) : null}
        {hasTags ? (
          <span className="flex items-center gap-1 text-xs text-[var(--track-text-muted)]">
            <TagsIcon className="size-3 shrink-0" />
            <span className="truncate">{tagNames.join(", ")}</span>
          </span>
        ) : null}
      </button>
      <div className="flex shrink-0 flex-col items-end">
        {isRunning(entry) ? (
          <LiveDuration className="shrink-0 text-xs font-semibold tabular-nums" entry={entry} />
        ) : (
          <span className="shrink-0 text-xs font-semibold tabular-nums">
            {formatClockDuration(resolveEntryDurationSeconds(entry), durationFormat)}
          </span>
        )}
        <button
          aria-label={t("continueTimeEntry", { description })}
          className="flex h-10 w-11 items-center justify-end rounded-lg pr-1 text-[var(--track-text)] active:bg-[var(--track-accent-tint)]"
          onClick={() => onContinue(entry)}
          type="button"
        >
          <PlayIcon className="size-3.5" />
        </button>
      </div>
    </div>
  );
}
