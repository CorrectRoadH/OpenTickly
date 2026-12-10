import { Globe, TriangleAlert } from "lucide-react";
import { type ReactElement } from "react";
import { useTranslation } from "react-i18next";

/*
 * The anti-impersonation line of the consent page (docs/mcp/oauth.md →
 * "Client registration"): a CIMD client shows the host of its client_id URL;
 * a DCR client has no verified address and is labelled as unverified, never
 * left blank.
 */
export function OAuthClientIdentity({ clientHost }: { clientHost?: string }): ReactElement {
  const { t } = useTranslation("auth");

  if (!clientHost) {
    return (
      <div
        className="space-y-1 rounded-[10px] border-2 border-[var(--track-warning-fill)] bg-[var(--track-warning-surface-strong)] p-3"
        data-testid="oauth-consent-client-unverified"
      >
        <p className="flex items-center gap-2 text-[14px] font-semibold text-[var(--track-warning-text-strong)]">
          <TriangleAlert aria-hidden="true" className="size-4 shrink-0" />
          {t("oauthConsent.unverifiedLabel")}
        </p>
        <p className="text-[12px] leading-5 text-[var(--track-warning-text)]">
          {t("oauthConsent.unverifiedHint")}
        </p>
      </div>
    );
  }

  return (
    <div
      className="space-y-1 rounded-[10px] border-2 border-[var(--track-accent)] bg-[var(--track-surface)] p-3"
      data-testid="oauth-consent-client-host"
    >
      <p className="text-[11px] font-semibold uppercase text-[var(--track-text-muted)]">
        {t("oauthConsent.clientHostLabel")}
      </p>
      <p className="flex items-center gap-2 break-all text-[16px] font-semibold text-[var(--track-text)]">
        <Globe aria-hidden="true" className="size-4 shrink-0 text-[var(--track-accent)]" />
        {clientHost}
      </p>
      <p className="text-[12px] leading-5 text-[var(--track-text-muted)]">
        {t("oauthConsent.clientHostHint")}
      </p>
    </div>
  );
}
