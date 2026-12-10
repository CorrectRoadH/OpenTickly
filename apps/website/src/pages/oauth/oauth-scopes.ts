/*
 * Plain-language labels for MCP OAuth scopes (docs/mcp/oauth.md → "Scopes").
 * Keys are relative to the namespace prefix the caller passes in, so the
 * consent page and Connected apps can phrase the same scope differently.
 */

export const oauthScopeLabelKeys: Record<string, string> = {
  "time:read": "scopeTimeRead",
  "time:write": "scopeTimeWrite",
};

export function sortOAuthScopes(scopes: readonly string[]): string[] {
  const order = Object.keys(oauthScopeLabelKeys);
  const rank = (scope: string) => {
    const index = order.indexOf(scope);
    return index === -1 ? order.length : index;
  };
  return [...new Set(scopes)].sort((a, b) => rank(a) - rank(b) || a.localeCompare(b));
}
