import { type ReactElement } from "react";

import { useOAuthAuthorizationRequestQuery } from "../../shared/query/web-shell-oauth.ts";
import { OAuthConsentPanel } from "./OAuthConsentPanel.tsx";
import { ConsentStatus, consentErrorKind } from "./OAuthConsentStatus.tsx";

type OAuthConsentPageProps = {
  requestId?: string;
  sessionEmail: string;
};

/*
 * `/oauth/consent?request=<id>` (docs/mcp/oauth.md → "Authorization code flow").
 * The route guarantees a web session. This page loads the pending request and
 * shows either the consent panel or a status page; it never redirects on its
 * own except to the `redirect_to` the Web API returns for a decision.
 */
export function OAuthConsentPage({ requestId, sessionEmail }: OAuthConsentPageProps): ReactElement {
  if (!requestId) {
    return <ConsentStatus kind="missing" />;
  }
  return <OAuthConsentRequest requestId={requestId} sessionEmail={sessionEmail} />;
}

function OAuthConsentRequest({
  requestId,
  sessionEmail,
}: {
  requestId: string;
  sessionEmail: string;
}): ReactElement {
  const query = useOAuthAuthorizationRequestQuery(requestId);

  if (query.isPending) {
    return <ConsentStatus kind="loading" />;
  }
  if (query.isError) {
    const terminal = consentErrorKind(query.error);
    if (terminal) {
      return <ConsentStatus kind={terminal} />;
    }
    return <ConsentStatus kind="failed" onRetry={() => void query.refetch()} />;
  }
  return (
    <OAuthConsentPanel request={query.data} requestId={requestId} sessionEmail={sessionEmail} />
  );
}
