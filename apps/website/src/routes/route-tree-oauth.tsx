import { Navigate, createRoute } from "@tanstack/react-router";
import { Suspense, useState } from "react";

import { buildLoginRedirectSearch } from "../shared/lib/return-path.ts";
import { useSessionBootstrapQuery } from "../shared/query/web-shell.ts";
import { parseOAuthConsentSearch } from "../shared/url-state/oauth-consent-location.ts";
import { rootRoute } from "./root-route.tsx";
import { OAuthConsentPage } from "./route-tree-lazy-pages.tsx";
import {
  isSessionAccessDenied,
  pageSpinner,
  SessionPendingPanel,
  SessionUnavailablePanel,
} from "./route-tree-shared.tsx";

// The consent page needs a web session but not the app shell. Without a
// session it sends the user through the normal login (password + TOTP, or SSO)
// and returns to this exact URL afterwards (docs/mcp/oauth.md step 4).
export const oauthConsentRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/oauth/consent",
  validateSearch: parseOAuthConsentSearch,
  component: OAuthConsentRouteComponent,
});

function OAuthConsentRouteComponent() {
  const { request } = oauthConsentRoute.useSearch();
  const sessionQuery = useSessionBootstrapQuery();

  if (sessionQuery.isPending) {
    return <SessionPendingPanel />;
  }

  if (isSessionAccessDenied(sessionQuery.error)) {
    return <LoginWithReturnPath />;
  }

  if (sessionQuery.isError || !sessionQuery.data) {
    return <SessionUnavailablePanel />;
  }

  return (
    <Suspense fallback={pageSpinner}>
      <OAuthConsentPage requestId={request} sessionEmail={sessionQuery.data.user.email} />
    </Suspense>
  );
}

// Captures the consent URL once at mount. This component stays mounted while
// the lazy login page loads, so reading the live router href here would
// re-navigate from `/login?redirect=…` to a bare `/login`.
function LoginWithReturnPath() {
  const [href] = useState(() => routerHrefAtMount());
  return <Navigate replace search={buildLoginRedirectSearch(href)} to="/login" />;
}

function routerHrefAtMount(): string {
  return `${window.location.pathname}${window.location.search}${window.location.hash}`;
}
