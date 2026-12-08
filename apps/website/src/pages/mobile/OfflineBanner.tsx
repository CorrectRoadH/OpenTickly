import { useTranslation } from "react-i18next";
import { type ReactElement, type ReactNode, useEffect, useState } from "react";
import { CheckCircle2, CloudUpload, TriangleAlert, WifiOff } from "lucide-react";

import { useOnlineStatusWithTransition } from "../../shared/hooks/useOnlineStatus.ts";
import { resolveSyncBanner, type LastReplay } from "../../shared/pwa/sync-banner-state.ts";
import { onReplaySettled, retryPendingSync, useSyncStatus } from "../../shared/pwa/sync-status.ts";

const REPLAY_NOTICE_MS = 4000;
const REJECTED_NOTICE_MS = 8000;

export function OfflineBanner(): ReactElement | null {
  const { t } = useTranslation("mobile");
  const { isOnline, wasOffline } = useOnlineStatusWithTransition();
  const { pending } = useSyncStatus();
  const [lastReplay, setLastReplay] = useState<LastReplay>(null);

  useEffect(() => {
    let timer: ReturnType<typeof setTimeout> | undefined;
    const unsubscribe = onReplaySettled(({ synced, rejected }) => {
      clearTimeout(timer);
      setLastReplay({ synced, rejected });
      timer = setTimeout(
        () => setLastReplay(null),
        rejected > 0 ? REJECTED_NOTICE_MS : REPLAY_NOTICE_MS,
      );
    });
    return () => {
      clearTimeout(timer);
      unsubscribe();
    };
  }, []);

  const state = resolveSyncBanner({ isOnline, wasOffline, pending, lastReplay });

  switch (state.kind) {
    case "hidden":
      return null;
    case "offline":
      return (
        <BannerRow tone="warning">
          <WifiOff aria-hidden className="size-4 shrink-0" />
          <span>
            {state.pending > 0
              ? t("offlinePending", { count: state.pending })
              : t("offlineMessage")}
          </span>
        </BannerRow>
      );
    case "pending":
      return (
        <BannerRow tone="info">
          <CloudUpload aria-hidden className="size-4 shrink-0" />
          <span>{t("syncPending", { count: state.pending })}</span>
          <button
            className="-my-1 min-h-9 rounded-full px-3 font-semibold underline underline-offset-2"
            onClick={retryPendingSync}
            type="button"
          >
            {t("syncRetry")}
          </button>
        </BannerRow>
      );
    case "rejected":
      return (
        <BannerRow tone="danger">
          <TriangleAlert aria-hidden className="size-4 shrink-0" />
          <span>{t("syncRejected", { count: state.rejected })}</span>
        </BannerRow>
      );
    case "synced":
      return (
        <BannerRow tone="success">
          <CheckCircle2 aria-hidden className="size-4 shrink-0" />
          <span>{t("offlineSynced", { count: state.synced })}</span>
        </BannerRow>
      );
    case "reconnected":
      return (
        <BannerRow tone="success">
          <span>{t("connectionRestored")}</span>
        </BannerRow>
      );
  }
}

const toneClasses = {
  danger: "bg-rose-700/95",
  info: "bg-sky-700/95",
  success: "bg-emerald-600/90",
  warning: "bg-amber-600/90",
} as const;

function BannerRow({
  children,
  tone,
}: {
  children: ReactNode;
  tone: keyof typeof toneClasses;
}): ReactElement {
  return (
    <div
      className={`flex items-center justify-center gap-2 px-4 py-2 text-[13px] font-medium text-white ${toneClasses[tone]}`}
      data-testid="offline-sync-banner"
      role="status"
    >
      {children}
    </div>
  );
}
