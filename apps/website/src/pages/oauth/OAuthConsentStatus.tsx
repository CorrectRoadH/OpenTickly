import { getAppButtonClassName } from "@opentickly/web-ui";
import { CircleAlert, LoaderCircle } from "lucide-react";
import { type ReactElement } from "react";
import { useTranslation } from "react-i18next";

import { PublicStatusPage } from "../../app/PublicStatusPage.tsx";
import { WebApiError } from "../../shared/api/web-client.ts";

export type ConsentTerminalKind = "expired" | "unavailable";

/*
 * Maps Web API failures that end the consent flow (OAuthWebError): 404
 * `authorization_request_not_found` → expired/consumed; 503 `oauth_unavailable`
 * → the instance has no site URL. Anything else is retryable.
 */
export function consentErrorKind(error: unknown): ConsentTerminalKind | null {
  if (!(error instanceof WebApiError)) return null;
  if (error.status === 404) return "expired";
  if (error.status === 503 || error.code === "oauth_unavailable") return "unavailable";
  return null;
}

type ConsentStatusProps =
  | { kind: "loading" | "missing" | ConsentTerminalKind }
  | { kind: "failed"; onRetry: () => void };

export function ConsentStatus(props: ConsentStatusProps): ReactElement {
  const { t } = useTranslation("auth");
  const badge = t("oauthConsent.badge");

  if (props.kind === "loading") {
    return (
      <PublicStatusPage
        badge={badge}
        description={t("oauthConsent.loadingDescription")}
        icon={LoaderCircle}
        title={t("oauthConsent.loadingTitle")}
      >
        <div data-testid="oauth-consent-loading" />
      </PublicStatusPage>
    );
  }

  const copy = {
    expired: ["expiredTitle", "expiredDescription"],
    failed: ["loadFailedTitle", "loadFailedDescription"],
    missing: ["missingRequestTitle", "missingRequestDescription"],
    unavailable: ["unavailableTitle", "unavailableDescription"],
  }[props.kind];

  return (
    <PublicStatusPage
      badge={badge}
      description={t(`oauthConsent.${copy[1]}`)}
      icon={CircleAlert}
      title={t(`oauthConsent.${copy[0]}`)}
      tone="error"
    >
      <div className="flex flex-col gap-3" data-testid={`oauth-consent-${props.kind}`}>
        {props.kind === "failed" ? (
          <button
            className={getAppButtonClassName({ className: "w-full" })}
            onClick={props.onRetry}
            type="button"
          >
            {t("oauthConsent.retry")}
          </button>
        ) : null}
        <a
          className={getAppButtonClassName({ className: "w-full", variant: "secondary" })}
          href="/"
        >
          {t("oauthConsent.goHome")}
        </a>
      </div>
    </PublicStatusPage>
  );
}
