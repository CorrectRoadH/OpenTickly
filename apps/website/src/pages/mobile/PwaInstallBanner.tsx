import { useTranslation } from "react-i18next";
import { type ReactElement, useState } from "react";
import { Share, X } from "lucide-react";

import {
  isIosDevice,
  isStandaloneDisplay,
  promptInstall,
  resolveInstallBannerMode,
  useInstallPromptAvailable,
} from "../../shared/pwa/install-prompt.ts";

const DISMISSED_KEY = "pwa-install-banner-dismissed";

function readDismissed(): boolean {
  try {
    return localStorage.getItem(DISMISSED_KEY) !== null;
  } catch {
    return false;
  }
}

export function PwaInstallBanner(): ReactElement | null {
  const { t } = useTranslation("mobile");
  const canPrompt = useInstallPromptAvailable();
  const [dismissed, setDismissed] = useState(readDismissed);
  // Display mode and platform do not change while this page is open.
  const [standalone] = useState(isStandaloneDisplay);
  const [isIos] = useState(() => isIosDevice());

  const mode = resolveInstallBannerMode({ standalone, dismissed, isIos, canPrompt });
  if (mode === null) return null;

  const dismiss = () => {
    setDismissed(true);
    try {
      localStorage.setItem(DISMISSED_KEY, "1");
    } catch {
      // The banner stays hidden for this page even without storage.
    }
  };

  return (
    <div
      className="flex items-center gap-3 bg-[var(--track-accent)]/15 px-4 py-3"
      data-testid="pwa-install-banner"
    >
      <div className="min-w-0 flex-1 text-[13px] leading-snug text-[var(--track-text)]">
        {mode === "ios-instructions" ? (
          <p>
            {t("pwaIosBefore")}
            <Share
              aria-label={t("pwaIosShareIcon")}
              className="mx-1 inline size-4 align-text-bottom"
            />
            {t("pwaIosAfter")}
          </p>
        ) : (
          <p>{t("pwaInstallPrompt")}</p>
        )}
      </div>
      {mode === "install-button" ? (
        <button
          className="min-h-9 shrink-0 rounded-full bg-[var(--track-accent)] px-4 text-[13px] font-semibold text-white"
          onClick={() => void promptInstall()}
          type="button"
        >
          {t("pwaInstall")}
        </button>
      ) : null}
      <button
        aria-label={t("closeBanner")}
        className="-my-1 flex size-9 shrink-0 items-center justify-center rounded-full text-[var(--track-text-muted)] transition active:bg-white/5"
        onClick={dismiss}
        type="button"
      >
        <X className="size-4" />
      </button>
    </div>
  );
}
