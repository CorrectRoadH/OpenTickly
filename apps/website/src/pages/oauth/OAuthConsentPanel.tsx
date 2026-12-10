import { AppButton, AppInlineNotice } from "@opentickly/web-ui";
import { Check, ShieldCheck } from "lucide-react";
import { type ReactElement, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

import { PublicMainPanelFrame } from "../../app/PublicMainPanelFrame.tsx";
import { WebApiError } from "../../shared/api/web-client.ts";
import {
  type OAuthAuthorizationRequest,
  useOAuthDecisionMutation,
} from "../../shared/query/web-shell-oauth.ts";
import { OAuthClientIdentity } from "./OAuthClientIdentity.tsx";
import {
  ConsentStatus,
  consentErrorKind,
  type ConsentTerminalKind,
} from "./OAuthConsentStatus.tsx";
import { oauthScopeLabelKeys, sortOAuthScopes } from "./oauth-scopes.ts";

type OAuthConsentPanelProps = {
  request: OAuthAuthorizationRequest;
  requestId: string;
  sessionEmail: string;
};

type Decision = "approve" | "deny";

export function OAuthConsentPanel({
  request,
  requestId,
  sessionEmail,
}: OAuthConsentPanelProps): ReactElement {
  const { t } = useTranslation("auth");
  const decision = useOAuthDecisionMutation(requestId);
  const [submitted, setSubmitted] = useState<Decision | null>(null);
  const [terminal, setTerminal] = useState<ConsentTerminalKind | null>(null);
  const [failed, setFailed] = useState(false);
  // No scope requested means `time:read` (docs/mcp/oauth.md → "Scopes").
  const scopes = sortOAuthScopes(request.scopes.length > 0 ? request.scopes : ["time:read"]);

  async function decide(choice: Decision): Promise<void> {
    setFailed(false);
    setSubmitted(choice);
    try {
      const result = await decision.mutateAsync(choice);
      window.location.assign(result.redirect_to);
    } catch (error) {
      setSubmitted(null);
      const terminalKind = consentErrorKind(error);
      if (terminalKind) {
        setTerminal(terminalKind);
        return;
      }
      if (error instanceof WebApiError && error.status === 401) {
        const here = `${window.location.pathname}${window.location.search}`;
        window.location.assign(`/login?${new URLSearchParams({ redirect: here })}`);
        return;
      }
      setFailed(true);
      toast.error(t("oauthConsent.decisionFailed"));
    }
  }

  if (terminal) {
    return <ConsentStatus kind={terminal} />;
  }

  const busy = submitted !== null;

  return (
    <PublicMainPanelFrame
      badge={t("oauthConsent.badge")}
      headerGraphic={
        <div className="flex size-12 items-center justify-center rounded-full bg-[var(--track-accent-tint)] text-[var(--track-accent)]">
          <ShieldCheck aria-hidden="true" className="size-6" strokeWidth={1.8} />
        </div>
      }
      title={t("oauthConsent.title", { client: request.client_name })}
    >
      <div className="space-y-5" data-testid="oauth-consent-page">
        <OAuthClientIdentity clientHost={request.client_host} />

        <section className="space-y-2">
          <h2 className="text-[14px] font-semibold text-[var(--track-text)]">
            {t("oauthConsent.scopesHeading")}
          </h2>
          <ul className="space-y-2" data-testid="oauth-consent-scopes">
            {scopes.map((scope) => {
              const key = oauthScopeLabelKeys[scope];
              return (
                <li className="flex items-start gap-2 text-[14px] leading-5" key={scope}>
                  <Check
                    aria-hidden="true"
                    className="mt-0.5 size-4 shrink-0 text-[var(--track-accent)]"
                  />
                  <span className="text-[var(--track-text)]">
                    {key ? t(`oauthConsent.${key}`) : t("oauthConsent.scopeUnknown", { scope })}
                  </span>
                </li>
              );
            })}
          </ul>
          <p className="text-[12px] leading-5 text-[var(--track-text-muted)]">
            {t("oauthConsent.permissionsNote")}
          </p>
        </section>

        <dl className="space-y-1 border-t border-[var(--track-border)] pt-3 text-[13px] leading-5">
          <div className="flex flex-wrap gap-x-1">
            <dt className="text-[var(--track-text-muted)]">
              {t("oauthConsent.redirectHostLabel")}
            </dt>
            <dd
              className="break-all font-semibold text-[var(--track-text)]"
              data-testid="oauth-consent-redirect-host"
            >
              {request.redirect_host}
            </dd>
          </div>
          <div className="text-[var(--track-text-muted)]">
            {t("oauthConsent.signedInAs", { email: sessionEmail })}
          </div>
        </dl>

        {failed ? (
          <AppInlineNotice tone="error">{t("oauthConsent.decisionFailed")}</AppInlineNotice>
        ) : null}

        <div className="flex gap-3">
          <AppButton
            className="flex-1"
            data-testid="oauth-consent-deny"
            disabled={busy}
            onClick={() => void decide("deny")}
            type="button"
            variant="secondary"
          >
            {submitted === "deny" ? t("oauthConsent.redirecting") : t("oauthConsent.deny")}
          </AppButton>
          <AppButton
            className="flex-1"
            data-testid="oauth-consent-approve"
            disabled={busy}
            onClick={() => void decide("approve")}
            type="button"
          >
            {submitted === "approve" ? t("oauthConsent.redirecting") : t("oauthConsent.approve")}
          </AppButton>
        </div>
      </div>
    </PublicMainPanelFrame>
  );
}
