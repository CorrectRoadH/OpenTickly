import { type ReactNode, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { X } from "lucide-react";
import type { GithubComTogglTogglApiInternalModelsTimeEntry as Entry } from "../../shared/api/generated/public-track/types.gen.ts";
import {
  useCreateTimeEntryMutation,
  type useStartTimeEntryMutation,
} from "../../shared/query/web-shell.ts";
import { TimerActionButton } from "../../shared/ui/TimerActionButton.tsx";
import { formatClockDuration } from "../../features/tracking/overview-data.ts";
import { MobileDraftFields, type DraftControls } from "./MobileDraftFields.tsx";

import { MobileTimerScanner } from "./MobileTimerScanner.tsx";
import { MobileDraftGrip } from "./MobileDraftGrip.tsx";
import { empty, useMobileDraft } from "./useMobileDraft.ts";
export type { DraftDetails } from "../../shared/pwa/mobile-draft.ts";

export function MobileTimerDraft({
  owner,
  workspaceId,
  recent,
  lastStop,
  start,
  onError,
  children,
  onDraftOpen,
}: {
  owner: string;
  workspaceId: number;
  recent: Entry[];
  lastStop?: string;
  start: ReturnType<typeof useStartTimeEntryMutation>;
  onError: () => void;
  children: ReactNode;
  onDraftOpen?: (open: boolean) => void;
}) {
  const { t } = useTranslation(["mobile", "tracking"]);
  const create = useCreateTimeEntryMutation(workspaceId);
  const [expanded, setExpanded] = useState(false);
  useEffect(() => {
    if (!expanded) return;
    onDraftOpen?.(true);
    return () => onDraftOpen?.(false);
  }, [expanded, onDraftOpen]);
  const { description, setDescription, details, setDetails, dirty, reset, switchMode } =
    useMobileDraft(owner);
  const [cursor, setCursor] = useState(0);
  const input = useRef<HTMLInputElement>(null);
  const controls = useRef<DraftControls>(null);
  const manual = !!details.stop;
  const [, tick] = useState(0);
  useEffect(() => {
    if (!expanded || manual) return;
    const timer = window.setInterval(
      () => tick((value) => value + 1),
      details.start ? 1000 : 60000,
    );
    return () => window.clearInterval(timer);
  }, [expanded, manual, details.start]);
  const duration = details.start
    ? Math.floor(
        ((details.stop ? Date.parse(details.stop) : Date.now()) - Date.parse(details.start)) / 1000,
      )
    : 0;
  const [busy, setBusy] = useState(false);
  const pending = busy || start.isPending || create.isPending;
  const invalid = manual
    ? duration <= 0
    : !!details.start && Date.parse(details.start) > Date.now();
  function close() {
    input.current?.blur();
    setExpanded(false);
  }
  async function save() {
    if (pending || invalid) return;
    const request = {
      ...details,
      description: description.trim(),
      start: details.start ?? new Date().toISOString(),
    };
    try {
      if (details.stop) await create.mutateAsync({ ...request, duration, stop: details.stop });
      else await start.mutateAsync(request);
      reset();
      close();
    } catch {
      onError();
    }
  }
  return (
    <div
      className={
        expanded
          ? "visual-viewport-frame safe-area-x z-40 flex flex-col bg-black/45 pt-[env(safe-area-inset-top)]"
          : "flex flex-col-reverse gap-2 [@media(max-height:480px)]:flex-row-reverse"
      }
      role={expanded ? "dialog" : undefined}
      aria-modal={expanded || undefined}
      aria-label={expanded ? t("timeEntryDescription") : undefined}
      data-testid={expanded ? "mobile-timer-draft" : undefined}
      onKeyDown={(event) => {
        if (
          event.key === "Escape" &&
          !event.defaultPrevented &&
          !event.nativeEvent.isComposing &&
          !pending
        ) {
          if (!controls.current?.dismiss()) close();
        }
      }}
    >
      {expanded ? (
        <button
          type="button"
          aria-label={t("cancelEditing")}
          className="min-h-3 shrink-0 basis-[5%] keyboard-open:basis-3"
          disabled={pending}
          tabIndex={-1}
          onClick={close}
        />
      ) : null}
      <div
        className={
          expanded
            ? "mobile-draft-sheet flex min-h-0 flex-1 flex-col rounded-t-2xl bg-[var(--track-surface)] px-4 pb-[env(safe-area-inset-bottom)] keyboard-open:pb-0"
            : "contents"
        }
      >
        {expanded ? <MobileDraftGrip close={close} disabled={pending} /> : null}
        {expanded ? (
          <div className="flex shrink-0 items-center justify-between">
            <button
              type="button"
              aria-label={t("cancel")}
              onClick={close}
              disabled={pending}
              className="-ml-3 grid size-11 shrink-0 place-items-center text-[var(--track-text-muted)]"
            >
              <X className="size-5" />
            </button>
            <div className="flex rounded-lg bg-[var(--track-panel)] p-0.5">
              {[t("timer"), t("tracking:addTimeEntry")].map((label, i) => (
                <button
                  type="button"
                  key={label}
                  disabled={pending}
                  aria-pressed={manual === (i === 1)}
                  className="min-h-8 rounded-md px-2 text-sm font-medium aria-pressed:bg-[var(--track-accent-tint)] aria-pressed:text-[var(--track-text-accent)]"
                  onClick={() => {
                    if (manual !== (i === 1)) switchMode();
                  }}
                >
                  {label}
                </button>
              ))}
            </div>
            {manual ? (
              <button
                type="button"
                className="min-h-11 min-w-11 font-semibold text-[var(--track-text-accent)] disabled:opacity-40"
                disabled={pending || invalid}
                onClick={save}
              >
                {t("save")}
              </button>
            ) : (
              <TimerActionButton
                size="sm"
                disabled={pending || invalid}
                isRunning={false}
                onClick={save}
              />
            )}
          </div>
        ) : null}
        {expanded ? (
          <div className="mt-3 shrink-0 text-[26px] font-bold tabular-nums keyboard-open:mt-0">
            {formatClockDuration(Math.max(0, duration))}
          </div>
        ) : null}
        <div
          className={
            expanded ? "flex shrink-0 items-center gap-2" : "flex min-w-0 flex-1 items-center gap-2"
          }
        >
          {!expanded ? (
            <MobileTimerScanner
              start={(params) =>
                start.mutateAsync({
                  ...params,
                  description: params.description ?? "",
                  start: new Date().toISOString(),
                })
              }
            />
          ) : null}
          <div className="relative min-w-0 flex-1">
            <input
              ref={input}
              className={
                expanded
                  ? "min-h-11 w-full bg-transparent pr-10 text-lg caret-[var(--track-accent)] outline-none placeholder:text-[var(--track-text-muted)]"
                  : "min-h-11 w-full rounded-xl border border-[var(--track-border)] bg-[var(--track-surface)] px-3 py-2 pr-10 text-base outline-none placeholder:text-[var(--track-text-muted)]"
              }
              readOnly={pending}
              enterKeyHint="go"
              placeholder={t("whatAreYouWorkingOn")}
              value={description}
              onFocus={() => setExpanded(true)}
              onChange={(event) => {
                setDescription(event.target.value);
                setCursor(event.target.selectionStart ?? 0);
              }}
              onSelect={(event) => setCursor(event.currentTarget.selectionStart ?? 0)}
              onKeyDown={(event) => {
                if (
                  event.nativeEvent.isComposing ||
                  event.keyCode === 229 ||
                  controls.current?.handleKeyDown(event)
                )
                  return;
                if (event.key === "Enter") {
                  event.preventDefault();
                  void save();
                }
              }}
            />
            {description ? (
              <button
                type="button"
                className="absolute right-0 top-1/2 grid size-10 -translate-y-1/2 place-items-center text-[var(--track-text-muted)]"
                aria-label={t("clearDraft")}
                disabled={pending}
                onClick={() => {
                  setDescription("");
                  input.current?.focus();
                }}
              >
                <X className="size-4" />
              </button>
            ) : null}
          </div>
          {!expanded ? (
            <TimerActionButton
              disabled={pending}
              isRunning={false}
              onClick={() => {
                if (manual || invalid || details.start) input.current?.focus();
                else void save();
              }}
            />
          ) : null}
        </div>
        {expanded ? (
          <fieldset
            disabled={pending}
            className="min-h-0 min-w-0 flex-1 overflow-y-auto overscroll-contain pb-5"
          >
            <MobileDraftFields
              ref={controls}
              setBusy={setBusy}
              workspaceId={workspaceId}
              description={description}
              cursor={cursor}
              details={details}
              change={setDetails}
              recent={recent}
              lastStop={lastStop}
              describe={(value) => {
                setDescription(value);
                setCursor(value.length);
                input.current?.focus();
              }}
              duration={duration}
              invalid={invalid}
            />
            {dirty ? (
              <button
                className="mt-2 min-h-11 w-full text-sm text-[var(--track-danger-text)]"
                type="button"
                onClick={() => {
                  reset();
                  close();
                }}
              >
                {t("discardDraft")}
              </button>
            ) : null}
          </fieldset>
        ) : null}
      </div>
      {!expanded && !description && details === empty ? children : null}
    </div>
  );
}
