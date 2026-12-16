import { useRef, useState, useEffect } from "react";
import { Link2, QrCode, X } from "lucide-react";
import { QRCodeSVG } from "qrcode.react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { buildTimerStartLink } from "../../shared/url-state/timer-location.ts";
import { copyToClipboard } from "../../shared/lib/clipboard.ts";

export function MobileStartLink(props: Parameters<typeof buildTimerStartLink>[0]) {
  const { t } = useTranslation(["mobile", "tracking", "profile"]);
  const [open, setOpen] = useState(false);
  const qr = useRef<HTMLButtonElement>(null);
  const panel = useRef<HTMLDivElement>(null);
  const link = buildTimerStartLink(props);
  const empty = !link.includes("?");
  const canEncode = link.length <= 2500;
  useEffect(() => {
    if (!open) return;
    panel.current?.querySelector("button")?.focus({ preventScroll: true });
    panel.current?.scrollIntoView({ block: "nearest" });
  }, [open]);
  function close() {
    setOpen(false);
    qr.current?.focus();
  }
  const action =
    "flex min-h-11 items-center gap-2 rounded-xl border border-[var(--track-border)] px-3 text-left text-sm font-medium disabled:opacity-40";
  return (
    <div
      className="mt-3 flex flex-wrap gap-2"
      onKeyDown={(e) => {
        if (open && e.key === "Escape") {
          e.stopPropagation();
          close();
        }
      }}
    >
      <button
        type="button"
        disabled={empty}
        className={action}
        onClick={async () => {
          if (await copyToClipboard(link)) toast.success(t("profile:copied"));
          else setOpen(true);
        }}
      >
        <Link2 size={19} />
        {t("tracking:copyStartLink")}
      </button>
      <button
        type="button"
        ref={qr}
        disabled={empty}
        aria-expanded={open}
        className={action}
        onClick={() => setOpen(!open)}
      >
        <QrCode size={19} />
        {t("qrCode")}
      </button>
      {open && !empty ? (
        <div
          ref={panel}
          data-testid="start-link-qr"
          className="grid w-full min-w-0 justify-items-center gap-3 px-3 pb-4"
        >
          <div className="flex w-full items-center justify-between gap-3 text-xs text-[var(--track-text-muted)]">
            {canEncode ? t("linkDetails") : t("longLink")}
            <button
              type="button"
              className="grid size-11 shrink-0 place-items-center"
              aria-label={t("cancel")}
              onClick={close}
            >
              <X size={18} />
            </button>
          </div>
          {canEncode ? (
            <QRCodeSVG
              value={link}
              title={t("qrCode")}
              marginSize={4}
              size={220}
              className="h-auto max-w-full rounded-lg"
            />
          ) : null}
          <input
            type="text"
            aria-label={t("tracking:copyStartLink")}
            readOnly
            value={link}
            onFocus={(e) => e.currentTarget.select()}
            className="min-h-11 w-full min-w-0 rounded-lg bg-[var(--track-surface)] px-2 text-base"
          />
        </div>
      ) : null}
    </div>
  );
}
