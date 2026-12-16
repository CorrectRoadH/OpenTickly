import { useEffect, useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { Copy, Scissors, Star, Trash2 } from "lucide-react";
import { useOnlineStatus } from "../../shared/hooks/useOnlineStatus.ts";
import { formatClockDuration } from "../../features/tracking/overview-data.ts";
import {
  useCreateWorkspaceFavoriteMutation,
  useDeleteTimeEntryMutation,
  useCreateTimeEntryMutation,
  useUpdateTimeEntryMutation,
} from "../../shared/query/web-shell.ts";
import type { DraftDetails } from "./MobileTimerDraft.tsx";

const button =
  "flex min-h-12 w-full items-center justify-center gap-2 rounded-xl bg-[var(--track-panel)] px-3 text-sm font-medium active:bg-[var(--track-accent-tint)] disabled:opacity-50";

export function MobileEntrySheet({
  title,
  children,
  close,
}: {
  title: string;
  children: ReactNode;
  close: () => void;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  const { t } = useTranslation("mobile");
  useEffect(() => {
    const dialog = ref.current!;
    dialog.showModal?.();
    return () => dialog.close?.();
  }, []);
  return (
    <dialog
      open={typeof HTMLDialogElement.prototype.showModal !== "function"}
      ref={ref}
      aria-label={title}
      onCancel={(e) => {
        e.preventDefault();
        close();
      }}
      className="safe-area-x fixed inset-x-0 bottom-0 top-auto mx-auto max-h-[90dvh] w-full max-w-md rounded-t-3xl bg-[var(--track-surface)] px-4 pt-4 text-[var(--track-text)] backdrop:bg-black/50"
    >
      <div className="flex flex-col gap-2 pb-[max(1rem,env(safe-area-inset-bottom))]">
        <h2 className="break-words px-2 pb-2 text-center font-semibold">{title}</h2>
        {children}
        <button type="button" className={button} onClick={close}>
          {t("cancel")}
        </button>
      </div>
    </dialog>
  );
}

type Values = DraftDetails & {
  description: string;
  projectName: string | null;
  projectColor: string | null;
};
export function MobileEntryActions({
  values,
  workspaceId,
  id,
  timezone,
  duplicate,
  close,
  onFavorite,
}: {
  values: Values;
  workspaceId: number;
  id: number;
  timezone: string;
  duplicate: () => void;
  close: () => void;
  onFavorite?: () => void;
}) {
  const { t, i18n } = useTranslation("mobile");
  const online = useOnlineStatus();
  const [overlap, setOverlap] = useState(false);
  const { t: toastT } = useTranslation("toast");
  const favorite = useCreateWorkspaceFavoriteMutation(workspaceId);
  const remove = useDeleteTimeEntryMutation();
  const update = useUpdateTimeEntryMutation();
  const create = useCreateTimeEntryMutation(workspaceId);
  const [confirm, setConfirm] = useState<"delete" | "split" | null>(null);
  const [offset, setOffset] = useState<number>();
  const [saved, setSaved] = useState(false);
  const { start, stop, projectName, projectColor, ...fields } = values;
  const startMs = Date.parse(start ?? "");
  const seconds = Math.floor((Date.parse(stop ?? "") - startMs) / 1000);
  const first = offset ?? Math.floor(seconds / 2);
  const splitMs = startMs + first * 1000;
  const busy = update.isPending || create.isPending;
  async function split() {
    if (
      !navigator.onLine ||
      overlap ||
      id <= 0 ||
      !start ||
      !stop ||
      !Number.isFinite(splitMs) ||
      splitMs <= startMs ||
      splitMs >= Date.parse(stop) ||
      busy
    )
      return;
    const point = new Date(splitMs).toISOString();
    try {
      const result = await create.mutateAsync({
        ...fields,
        start: point,
        stop,
        duration: Math.round((Date.parse(stop) - splitMs) / 1000),
      });
      if (!navigator.onLine || !result?.id || result.id <= 0) {
        setOverlap(true);
        return;
      }
      await update.mutateAsync({
        workspaceId,
        timeEntryId: id,
        request: { ...fields, projectName, projectColor, start, stop: point },
      });
      close();
    } catch {
      // Network failures may also enqueue the write for later replay.
      setOverlap(true);
    }
  }
  return (
    <>
      {seconds > 0 ? (
        <button className={button} type="button" onClick={duplicate}>
          <Copy size={17} />
          {t("duplicateEntry")}
        </button>
      ) : null}
      {seconds >= 2 && id > 0 && !online && !confirm ? (
        <p role="status" className="text-center text-sm">
          {t("entrySplitOffline")}
        </p>
      ) : null}
      {seconds >= 2 && id > 0 ? (
        <button
          className={button}
          type="button"
          disabled={!online || overlap}
          onClick={() => {
            setOffset(undefined);
            setConfirm("split");
          }}
        >
          <Scissors size={17} />
          {t("splitEntry")}
        </button>
      ) : null}
      <button
        className={button}
        type="button"
        disabled={favorite.isPending || saved}
        onClick={() => {
          void favorite
            .mutateAsync(fields)
            .then(() => {
              setSaved(true);
              onFavorite?.();
            })
            .catch(() => toast.error(t("entryFavoriteFailed")));
        }}
      >
        <Star size={17} />
        {saved ? t("entryFavorited") : t("favoriteEntry")}
      </button>
      <button
        className={button + " text-[var(--track-danger-text)]"}
        aria-label={t("deleteThisTimeEntry")}
        type="button"
        disabled={remove.isPending}
        onClick={() => setConfirm("delete")}
      >
        <Trash2 size={17} />
        {t("deleteEntry")}
      </button>
      {confirm === "delete" ? (
        <MobileEntrySheet title={t("entryDeletePrompt")} close={() => setConfirm(null)}>
          <button
            type="button"
            className={button + " text-[var(--track-danger-text)]"}
            onClick={() => {
              setConfirm(null);
              close();
              void remove
                .mutateAsync({ workspaceId, timeEntryId: id })
                .catch(() => toast.error(toastT("failedToDeleteTimeEntry")));
            }}
          >
            {t("confirmEntryDelete")}
          </button>
        </MobileEntrySheet>
      ) : null}
      {confirm === "split" ? (
        <MobileEntrySheet
          title={t("splitEntry")}
          close={() => {
            if (overlap) close();
            else if (!busy) setConfirm(null);
          }}
        >
          {overlap ? (
            <p role="alert" className="text-sm text-[var(--track-danger-text)]">
              {t("entrySplitOverlap")}
            </p>
          ) : !online ? (
            <p role="status">{t("entrySplitOffline")}</p>
          ) : null}
          <label className="flex flex-col items-center gap-2 text-base tabular-nums">
            {new Date(splitMs).toLocaleString(i18n?.language, { timeZone: timezone })}
            <input
              className="h-11 w-full accent-[var(--track-accent)]"
              type="range"
              min={1}
              max={seconds - 1}
              value={first}
              aria-label={t("splitEntry")}
              disabled={busy || overlap || !online}
              onChange={(e) => setOffset(e.currentTarget.valueAsNumber)}
            />
          </label>
          <div className="flex justify-between tabular-nums">
            <span>{formatClockDuration(first)}</span>
            <span>{formatClockDuration(seconds - first)}</span>
          </div>
          <button
            className={button + " text-[var(--track-text-accent)]"}
            type="button"
            disabled={busy || overlap || !online}
            onClick={() => void split()}
          >
            {t("confirmEntrySplit")}
          </button>
        </MobileEntrySheet>
      ) : null}
    </>
  );
}
