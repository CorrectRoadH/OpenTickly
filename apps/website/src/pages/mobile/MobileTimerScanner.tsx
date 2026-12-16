import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { ScanLine, X, ImagePlus } from "lucide-react";
import { parseScan } from "../../shared/pwa/timer-scan.ts";
import type { StartParams } from "../../shared/url-state/timer-location.ts";
import { useCurrentTimeEntryQuery } from "../../shared/query/web-shell.ts";
import { decodeImage, decodeFrame } from "./scan-image.ts";

type Start = (params: StartParams) => Promise<unknown>;
export function MobileTimerScanner({ start }: { start: Start }) {
  const [open, setOpen] = useState(false);
  const { t } = useTranslation("mobile");
  return (
    <>
      <button
        className="grid size-11 shrink-0 place-items-center rounded-xl bg-[var(--track-surface)] text-[var(--track-text-accent)]"
        aria-label={t("scanTimer")}
        type="button"
        onClick={() => setOpen(true)}
      >
        <ScanLine size={22} />
      </button>
      {open ? <Scanner start={start} setOpen={setOpen} /> : null}
    </>
  );
}

function Scanner({ start, setOpen }: { start: Start; setOpen: (value: boolean) => void }) {
  function close() {
    setOpen(false);
  }
  const { t } = useTranslation(["mobile", "toast", "auth", "tracking"]);
  const dialog = useRef<HTMLDialogElement>(null);
  const video = useRef<HTMLVideoElement>(null);
  const file = useRef<HTMLInputElement>(null);
  const [preview, setPreview] = useState<StartParams | null>(null);
  const [error, setError] = useState("");
  const [reading, setReading] = useState(false);
  const [pending, setPending] = useState(false);
  const current = useCurrentTimeEntryQuery();
  const active = !preview && !error && !reading;
  useEffect(() => {
    const modal = dialog.current!;
    modal.showModal();
    const hide = () => {
      if (document.hidden) setOpen(false);
    };
    document.addEventListener("visibilitychange", hide);
    return () => {
      document.removeEventListener("visibilitychange", hide);
      modal.close();
    };
  }, [setOpen]);
  function accept(text: string | null) {
    const parsed = text && parseScan(text);
    if (parsed) {
      setPreview(parsed);
      setError("");
    } else setError(t("invalidScan"));
  }
  useEffect(() => {
    if (!active) return;
    let ended = false,
      stream: MediaStream | undefined,
      timeout: number | undefined;
    function stop() {
      stream?.getTracks().forEach((track) => track.stop());
    }
    async function frame() {
      if (ended || !video.current) return;
      try {
        const text = await decodeFrame(video.current);
        if (ended) return;
        if (text) {
          accept(text);
          return;
        }
        timeout = window.setTimeout(frame, 250);
      } catch {
        if (!ended) setError(t("scanUnavailable"));
      }
    }
    async function openCamera() {
      try {
        stream = await navigator.mediaDevices.getUserMedia({
          video: { facingMode: { ideal: "environment" } },
          audio: false,
        });
        if (ended || !video.current) {
          stop();
          return;
        }
        video.current.srcObject = stream;
        await video.current.play();
        await frame();
      } catch {
        if (!ended) setError(t("scanUnavailable"));
      }
    }
    void openCamera();
    return () => {
      ended = true;
      window.clearTimeout(timeout);
      stop();
    };
  }, [active, t]);
  async function confirm() {
    if (!preview || pending) return;
    setPending(true);
    try {
      const result = await current.refetch();
      if (!result.isSuccess || result.data?.id) {
        setError(t("scanBusy"));
        return;
      }
      if (!dialog.current?.open) return;
      await start(preview);
      close();
    } catch {
      setError(t("toast:failedToSaveTimeEntry"));
    } finally {
      setPending(false);
    }
  }
  const action =
    "flex min-h-12 w-full items-center justify-center gap-2 rounded-xl bg-[var(--track-accent-tint)] px-3 font-semibold text-[var(--track-text-accent)] disabled:opacity-50";
  return (
    <dialog
      ref={dialog}
      data-testid="timer-scanner"
      aria-label={t("scanTimer")}
      className="m-auto max-h-[90dvh] w-[min(92vw,24rem)] rounded-3xl bg-[var(--track-panel)] p-5 text-[var(--track-text)] backdrop:bg-black/70"
      onCancel={(e) => {
        e.preventDefault();
        if (!pending) close();
      }}
    >
      <div className="flex items-center justify-between">
        <h2 className="text-xl font-bold">{t("scanTimer")}</h2>
        <button
          type="button"
          className="grid size-11 place-items-center"
          aria-label={t("cancel")}
          onClick={close}
          disabled={pending}
        >
          <X />
        </button>
      </div>
      <div className="mt-3 grid gap-4">
        {active ? (
          <div className="relative overflow-hidden rounded-2xl bg-black">
            <video muted playsInline ref={video} className="aspect-square w-full object-cover" />
            <div className="absolute inset-[12%] rounded-xl border-2 border-[var(--track-accent)] shadow-[0_0_0_100px_#0006]" />
          </div>
        ) : null}
        {error ? (
          <p role="alert" className="text-sm">
            {error}
          </p>
        ) : null}
        {preview ? (
          <>
            <div className="grid gap-2 break-words rounded-xl bg-[var(--track-surface)] p-4 text-sm">
              <strong className="break-all text-lg">
                {preview.description || t("noDescription")}
              </strong>
              {preview.projectId ? (
                <span>
                  {t("project")} #{preview.projectId}
                </span>
              ) : null}
              {preview.taskId ? (
                <span>
                  {t("scanTask")} #{preview.taskId}
                </span>
              ) : null}
              {preview.tagIds ? (
                <span>
                  {t("tags")} #{preview.tagIds.join(", #")}
                </span>
              ) : null}
              {preview.billable ? <span>{t("billable")}</span> : null}
            </div>
            <button type="button" className={action} disabled={pending} onClick={confirm}>
              {t("scanStart")}
            </button>
          </>
        ) : (
          <>
            {error ? (
              <button type="button" className={action} onClick={() => setError("")}>
                {t("auth:retry")}
              </button>
            ) : null}
            <input
              hidden
              ref={file}
              type="file"
              accept="image/png,image/jpeg,image/webp"
              onChange={async (e) => {
                const picture = e.target.files?.[0];
                if (!picture) return;
                e.target.value = "";
                setReading(true);
                setError("");
                try {
                  accept(await decodeImage(picture));
                } catch {
                  setError(t("invalidScan"));
                } finally {
                  setReading(false);
                }
              }}
            />
            <button
              className={action}
              disabled={reading}
              type="button"
              onClick={() => file.current?.click()}
            >
              <ImagePlus size={18} />
              {t("scanImage")}
            </button>
          </>
        )}
      </div>
    </dialog>
  );
}
