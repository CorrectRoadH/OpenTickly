import { Ellipsis } from "lucide-react";
import { useState, useEffect, useRef, type ReactElement } from "react";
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
  onActions: (entry: GithubComTogglTogglApiInternalModelsTimeEntry) => void;
  onEdit?: (entry: GithubComTogglTogglApiInternalModelsTimeEntry) => void;
};

export function MobileTimeEntryRow({
  entry,
  onContinue,
  onEdit,
  onActions,
}: MobileTimeEntryRowProps): ReactElement {
  const { t } = useTranslation("mobile");
  const { durationFormat } = useUserPreferences();
  const color = resolveEntryColor(entry);
  const description = entry.description?.trim() || t("noDescription");
  const projectName = entry.project_name?.trim();
  const tagNames = entry.tags ?? [];
  const hasTags = tagNames.length > 0;

  const [reveal, setReveal] = useState<"continue" | "actions" | null>(null);
  const gesture = useRef<{ id: number; x: number; y: number; timer: number } | null>(null);
  const suppress = useRef(false);
  function cancel() {
    if (gesture.current) window.clearTimeout(gesture.current.timer);
    gesture.current = null;
  }
  useEffect(() => cancel, []);
  function more() {
    setReveal(null);
    onActions(entry);
  }
  function resume() {
    setReveal(null);
    onContinue(entry);
  }
  return (
    <div className="relative mx-2 mb-1.5 overflow-hidden rounded-xl">
      {reveal ? (
        <button
          type="button"
          data-testid="mobile-entry-reveal"
          className={
            "absolute inset-y-0 flex w-16 items-center justify-center rounded-xl bg-[var(--track-accent-tint)] text-[var(--track-text-accent)] " +
            (reveal === "actions" ? "right-0" : "left-0")
          }
          aria-label={
            reveal === "actions"
              ? t("entryActions", { description })
              : t("continueTimeEntry", { description })
          }
          onClick={reveal === "actions" ? more : resume}
        >
          {reveal === "actions" ? <Ellipsis /> : <PlayIcon className="size-5" />}
        </button>
      ) : null}
      <div
        className={
          "relative flex items-stretch gap-1 rounded-xl border border-[var(--track-border)] bg-[var(--track-panel)] pl-3 pr-2 pt-2 shadow-sm motion-safe:transition-transform " +
          (reveal === "actions" ? "-translate-x-16" : reveal === "continue" ? "translate-x-16" : "")
        }
      >
        <button
          onPointerDown={(e) => {
            cancel();
            if (e.button !== 0 || e.isPrimary === false) return;
            suppress.current = false;
            e.currentTarget.setPointerCapture?.(e.pointerId);
            gesture.current = {
              id: e.pointerId,
              x: e.clientX,
              y: e.clientY,
              timer: window.setTimeout(() => {
                cancel();
                suppress.current = true;
                more();
              }, 500),
            };
          }}
          onPointerMove={(e) => {
            const g = gesture.current;
            if (!g || e.pointerId !== g.id) return;
            const dx = e.clientX - g.x,
              dy = e.clientY - g.y;
            if (Math.max(Math.abs(dx), Math.abs(dy)) < 10) return;
            suppress.current = true;
            window.clearTimeout(g.timer);
            if (Math.abs(dy) >= Math.abs(dx)) {
              cancel();
              return;
            }
            if (Math.abs(dx) >= 40) setReveal(dx > 0 ? "continue" : "actions");
          }}
          onPointerUp={cancel}
          onPointerCancel={cancel}
          onLostPointerCapture={cancel}
          onContextMenu={(e) => e.preventDefault()}
          aria-label={t("editTimeEntry", { description })}
          className="flex touch-pan-y touch-pinch-zoom select-none [-webkit-touch-callout:none] min-h-11 min-w-0 flex-1 flex-col items-stretch gap-1 pb-2 text-left active:opacity-70"
          onClick={(e) => {
            if (e.detail && suppress.current) return;
            if (reveal) setReveal(null);
            else onEdit?.(entry);
          }}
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
        <button
          type="button"
          className="flex w-10 shrink-0 items-center justify-center self-stretch pb-2 text-[var(--track-text-muted)]"
          aria-label={t("entryActions", { description })}
          onClick={more}
        >
          <Ellipsis size={19} />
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
            onClick={resume}
            type="button"
          >
            <PlayIcon className="size-3.5" />
          </button>
        </div>
      </div>
    </div>
  );
}
