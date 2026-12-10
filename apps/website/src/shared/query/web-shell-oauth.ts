import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import {
  approveOauthAuthorizationRequest,
  denyOauthAuthorizationRequest,
  getOauthAuthorizationRequest,
  listOauthGrants,
  revokeOauthGrant,
} from "../api/web/index.ts";
import { unwrapWebApiResult } from "../api/web-client.ts";

/*
 * MCP OAuth Web API (docs/mcp/oauth.md → "Web API"), session-authenticated.
 * `client_host` is present only for CIMD clients; callers must label DCR
 * clients as unverified instead of rendering an empty host.
 */

export type {
  OAuthAuthorizationDecision,
  OAuthAuthorizationRequest,
  OAuthGrant,
  OAuthScope,
} from "../api/web/index.ts";

type OAuthDecision = "approve" | "deny";

const oauthGrantsQueryKey = ["web-oauth-grants"] as const;

export function useOAuthAuthorizationRequestQuery(id: string) {
  return useQuery({
    queryKey: ["web-oauth-authorization-request", id],
    queryFn: () => unwrapWebApiResult(getOauthAuthorizationRequest({ path: { id } })),
    // A pending request is single-use and short-lived: never retry a 404 and
    // never refetch in the background, which could flip the page to "expired"
    // while the user is still reading it.
    retry: false,
    refetchOnWindowFocus: false,
    staleTime: Infinity,
  });
}

export function useOAuthDecisionMutation(id: string) {
  return useMutation({
    mutationFn: (decision: OAuthDecision) =>
      unwrapWebApiResult(
        decision === "approve"
          ? approveOauthAuthorizationRequest({ path: { id } })
          : denyOauthAuthorizationRequest({ path: { id } }),
      ),
  });
}

export function useOAuthGrantsQuery() {
  return useQuery({
    queryKey: oauthGrantsQueryKey,
    queryFn: () => unwrapWebApiResult(listOauthGrants()),
  });
}

export function useRevokeOAuthGrantMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => unwrapWebApiResult(revokeOauthGrant({ path: { id } })),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: oauthGrantsQueryKey }),
  });
}
