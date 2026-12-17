# MCP OAuth authorization

The built-in MCP endpoint (`/mcp`) implements the authorization part of the MCP specification (protocol version `2026-07-28`). MCP clients such as claude.ai, ChatGPT, Cursor, and Claude Code can connect after the user signs in and approves access in the browser. The user does not need to copy an API token.

OpenTickly acts as both the protected resource (`/mcp`) and the OAuth 2.1 authorization server. Clients that use the existing API token as a bearer token keep working.

## Scope and non-goals

- Additive only. Track v9, Reports v3, and Webhooks v1 behave exactly as before. OAuth access tokens are accepted **only** at `/mcp`; every Toggl-compatible API rejects them.
- OAuth grants and tokens are authorization data, not tracked-time data. They are not exported, and leaving them behind when migrating to Toggl does not change any time entry.
- Not included: OpenID Connect provider features (ID tokens, userinfo), the client-credentials grant, the device-code grant, token exchange, and JWT access tokens.

## Discovery

| Endpoint | Standard | Content |
| --- | --- | --- |
| `GET /.well-known/oauth-protected-resource/mcp` | RFC 9728 | `resource` = `{site}/mcp`, `authorization_servers` = [`{site}`], `scopes_supported`, `bearer_methods_supported` = [`header`] |
| `GET /.well-known/oauth-authorization-server` | RFC 8414 | `issuer` = `{site}`; authorize, token, revocation, and registration endpoints; `response_types_supported` = [`code`]; `grant_types_supported` = [`authorization_code`, `refresh_token`]; `code_challenge_methods_supported` = [`S256`]; `token_endpoint_auth_methods_supported` = [`none`]; `client_id_metadata_document_supported` = `true`; `authorization_response_iss_parameter_supported` = `true`; `scopes_supported` |

`{site}` is the instance site URL from the existing site-URL setting (the same source SAML uses), without a trailing slash. It must be HTTPS, except for `localhost` during development. When the site URL is not configured, the discovery endpoints and `/oauth/*` return 503 and `/mcp` accepts API tokens only. Tokens are bound to `{site}/mcp`, so changing the site URL invalidates every existing OAuth grant; users reconnect their MCP clients.

A `/mcp` request without valid credentials returns 401 with `WWW-Authenticate: Bearer resource_metadata="{site}/.well-known/oauth-protected-resource/mcp", scope="time:read time:write"`. A valid token that lacks a scope the tool needs returns 403 with `error="insufficient_scope"` and the required `scope`.

## Scopes

| Scope | Allows |
| --- | --- |
| `time:read` | Read-only tools: `list_*` and `get_current_timer` |
| `time:write` | `create_time_entry`, `start_timer`, `stop_timer`, `update_time_entry`, `delete_time_entry` |

The consent screen asks for exactly the scopes requested; no scope requested means `time:read`. A request containing an unknown scope fails with `invalid_scope`.

`offline_access` is also accepted and advertised in the authorization server's `scopes_supported` (clients such as ChatGPT request it to obtain refresh tokens). It grants no tool access: refresh tokens are always issued, so it is dropped from the stored grant, not shown on the consent screen, and not returned in the token response's `scope`. A request with only `offline_access` is treated as `time:read`. The protected resource metadata lists only `time:read` and `time:write`. Scopes narrow what the MCP tools may do. They never widen what the user may do: every tool call still passes through the Track v9 permission checks for that user.

An API-token bearer has both scopes, the same power that token already has on the v9 API.

## Client registration

1. **Client ID Metadata Documents** (preferred). A `client_id` that is an HTTPS URL with a path is fetched and validated as specified in draft-ietf-oauth-client-id-metadata-document:
   - The document's `client_id` must equal the URL exactly. `client_name` and `redirect_uris` are required.
   - SSRF protection: HTTPS only, port 443; addresses that resolve to loopback, private, link-local, or metadata ranges are refused, checked on the address actually dialed; no redirects; 5 s timeout; 64 KiB limit; `application/json` only.
   - Fetched documents are cached according to HTTP cache headers, between 5 minutes and 24 hours.
   - The consent screen shows the `client_id` host next to `client_name`, so a client cannot pass itself off under another client's name. DCR clients have no verified host; the consent screen and Connected apps label them as unverified (dynamically registered) apps.
2. **Dynamic Client Registration** (RFC 7591, kept for clients that do not support CIMD yet; deprecated in MCP). `POST /oauth/register` creates public clients only (`token_endpoint_auth_method` = `none`) and never issues a client secret. Requests are rate-limited per IP. Registered clients that have no grant after 30 days are deleted.

Every client is public. PKCE protects the authorization code, and no client secret exists.

For both CIMD and DCR, `grant_types` (when present) must include `authorization_code`. Grant types the server does not support, such as `urn:ietf:params:oauth:grant-type:jwt-bearer` in claude.ai's metadata document, are ignored rather than rejected; the token endpoint only accepts `authorization_code` and `refresh_token`.

DCR `client_id` values look like `otk_client_<random>`. `client_name` is optional and defaults to the host of the first redirect URI. Private-use scheme redirects are accepted in DCR, because the registration is the client's own metadata. The rate limit is a burst of 10 per IP, then 1 per minute. When a CIMD response has no cache headers, or has `no-store` or `no-cache`, it is cached for the 5-minute minimum.

### Redirect URIs

- Matched exactly against the registered list or the CIMD document.
- Allowed: `https` URIs, and loopback `http://127.0.0.1`, `http://[::1]`, or `http://localhost` with any port (RFC 8252 §7.3; only the port may differ). Private-use URI schemes are accepted only when they appear in the client's metadata.
- Fragments are not allowed.

## Authorization code flow

`GET /oauth/authorize` requires `response_type=code`, `client_id`, `redirect_uri`, `code_challenge`, `code_challenge_method=S256`, `state`, and `resource`. `scope` is optional.

1. Validate the client and `redirect_uri` before anything else. If either is invalid, show an error page and never redirect.
2. `resource` must equal `{site}/mcp` (RFC 8707); otherwise redirect back with `invalid_target`. A missing `code_challenge` or a method other than `S256` redirects back with `invalid_request`.
3. Store the validated request as a pending authorization request (random ID, valid for 10 minutes, not yet bound to a user) and redirect the browser to `/oauth/consent?request=<id>`.
4. The consent page needs a web session. Without one, it sends the user to the normal login page and returns to the same consent URL afterwards. Login includes TOTP when the account has 2FA, so an OAuth grant never bypasses 2FA. SSO logins work the same way.
5. The consent page shows the client name, client_id host, redirect host, requested scopes in plain language, and Approve and Deny buttons. Decisions go through the session-authenticated Web API below. CSRF protection: the session cookie is `SameSite=Lax`, so cross-site POSTs carry no session, and the approve, deny, and grant-revoke endpoints are additionally wrapped in Go's `http.CrossOriginProtection`, which rejects cross-origin requests by `Sec-Fetch-Site` or `Origin`, including those from sibling subdomains. A cross-site request cannot approve a grant.
6. On Approve, issue a single-use authorization code (32 random bytes, stored as a SHA-256 hash, valid for 60 s). It is bound to the client, user, redirect URI, PKCE challenge, scopes, and resource. The browser is redirected with `code`, `state`, and `iss` (RFC 9207). On Deny, it is redirected with `error=access_denied`. In both cases the pending request is consumed.

### Web API (session-authenticated, defined in the OpenTickly web OpenAPI document)

| Method and path | Purpose |
| --- | --- |
| `GET /web/v1/oauth/authorization-requests/{id}` | Pending request details for the consent page: `client_name`, `client_host`, `redirect_host`, `scopes`, `expires_at`. 404 when unknown, expired, or consumed. |
| `POST /web/v1/oauth/authorization-requests/{id}/approve` | Approve as the session user. Returns `{ "redirect_to": "<redirect_uri>?code=…&state=…&iss=…" }`; the page navigates there. |
| `POST /web/v1/oauth/authorization-requests/{id}/deny` | Deny. Returns `{ "redirect_to": "<redirect_uri>?error=access_denied&state=…&iss=…" }`. |
| `GET /web/v1/me/oauth-grants` | Connected apps: `id`, `client_name`, `client_host`, `scopes`, `created_at`, `last_used_at`. |
| `DELETE /web/v1/me/oauth-grants/{id}` | Revoke a grant and all of its tokens. |

The consent page always shows. Remembered consent is not part of this design.

## Token endpoint

`POST /oauth/token` accepts form-encoded requests only and responds with `Cache-Control: no-store`.

- `grant_type=authorization_code` requires `code`, `redirect_uri`, `client_id`, `code_verifier`, and `resource`. Each must match the stored code, and the S256 verifier is checked in constant time. A code used a second time is rejected, and every token issued from that code is revoked (RFC 6749 §4.1.2).
- A request whose verifier, redirect URI, client, or resource does not match fails without consuming the code, so the legitimate holder can still redeem it.
- `grant_type=refresh_token` requires `refresh_token` and `client_id`; `scope` is optional and may only narrow. Narrowing applies to the issued access token only; the new refresh token keeps the grant's full scopes (RFC 6749 §6). Refresh tokens rotate on every use. Reusing an already-rotated refresh token revokes the whole token family.
- Response: `access_token`, `token_type=Bearer`, `expires_in`, `refresh_token`, `scope`.

| Token | Format | Lifetime |
| --- | --- | --- |
| Access token | `otk_at_` + 32 random bytes, base64url | 1 hour |
| Refresh token | `otk_rt_` + 32 random bytes, base64url | 30 days from last use, at most 180 days from the grant |

Only SHA-256 hashes are stored. Tokens are opaque and checked against the database, so revocation takes effect on the next request.

Code exchange, refresh, and `/mcp` verification also check that the user is still active.

Discovery, token, revoke, and register answer CORS with `Access-Control-Allow-Origin: *` and handle `OPTIONS`. They never read cookies, so browser-based clients such as the MCP Inspector can call them.

`POST /oauth/revoke` (RFC 7009) revokes an access or refresh token and the family it belongs to. It returns 200 even for unknown tokens.

## Token verification at /mcp

The `auth.RequireBearerToken` verifier tells the credential types apart by prefix:

- `otk_at_…`: look up the hash. The token must not be expired or revoked, its resource must be `{site}/mcp`, and its user must still be active (not deactivated or deleted). `TokenInfo` carries the user ID, scopes, expiration, and `Extra["credential"] = "oauth"`.
- Anything else: an API token, verified as today. Scopes are `time:read time:write`, with `Extra["credential"] = "api_token"`.

Each tool declares the scope it needs and checks `req.Extra.TokenInfo.Scopes`; a missing scope fails with `insufficient_scope`.

### In-process dispatch for OAuth callers

MCP tool calls still dispatch through the Track v9 routes. An OAuth caller has no API token to forward, so `/mcp` attaches a **trusted in-process principal** to the request's Go `context.Context`:

- Its context key type is unexported and lives in a small internal package (`internal/http/inprocess`). Only the MCP package constructs the value, and only on requests it builds itself.
- When this value is present, the v9 user resolver (`publicTrackUser`) uses it before looking at Basic auth or the session cookie. A network request cannot set a Go context value, so external behavior is unchanged.
- The principal carries the user ID only. The resolver loads the user through the normal identity service, so deactivation and deletion still apply.

API-token callers keep forwarding their token as today.

## Account UI

A grant is created when the user approves. Profile → **Connected apps** lists grants that are not revoked and still hold a usable refresh token: client name, client_id host, scopes, created and last-used times. Each grant has a Revoke button that revokes all of its tokens. Changing or resetting the password, enabling or disabling 2FA, closing the account, and an instance admin disabling the user revoke all of that user's OAuth grants.

## Persistence

One goose migration adds the following tables; it is purely additive.

- `oauth_clients`: DCR-registered clients. Columns: `client_id`, `client_name`, `redirect_uris`, `created_at`, `last_used_at`.
- `oauth_client_metadata_cache`: CIMD documents. Columns: `client_id` URL, document JSON, `fetched_at`, `expires_at`.
- `oauth_authorization_requests`: pending requests from `/oauth/authorize`. Columns: `id`, client, `client_name` snapshot, `redirect_uri`, `state`, `code_challenge`, scopes, resource, `expires_at`, `consumed_at`.
- `oauth_authorization_codes`: `code_hash`, `grant_id`, client, user, `redirect_uri`, `code_challenge`, scopes, resource, `expires_at`, `consumed_at`.
- `oauth_grants`: one row per approved authorization. Columns: user, client, `client_name` snapshot, scopes, resource, `created_at`, `last_used_at`, `revoked_at`. A grant is the token family.
- `oauth_tokens`: `token_hash`, `kind` (access or refresh), `grant_id`, scopes, `expires_at`, `revoked_at`, `rotated_at`, `created_at`.

Expired codes, tokens, and pending requests, grants approved but never redeemed after 1 day, and DCR clients without a grant for 30 days, are deleted by an hourly `oauthserver` cleanup worker started from `App.Start()`, following the audit-log cleanup worker. It always runs; the deletes are idempotent, so several instances can run it at the same time.

## Package layout

- `internal/oauthserver`: domain, application, Postgres store, HTTP transport for the discovery, authorize, token, revoke, and register endpoints, and the CIMD fetcher.
- `internal/mcp`: the verifier switches on the credential type; tools check scopes; the in-process principal is used for OAuth callers.
- `apps/website`: the `/oauth/consent` page and the Profile → Connected apps section.

## Acceptance

- Unit tests: PKCE, exact redirect matching, loopback port rule, CIMD validation and SSRF refusal, code single use and reuse revocation, refresh rotation and reuse revocation, scope narrowing, resource mismatch.
- PostgreSQL integration tests: full code → token → `/mcp` tool call → refresh → revoke; an OAuth access token gets 403 on `/api/v9/me`; a deactivated user's OAuth token is rejected.
- E2E: sign in, approve consent, and see the grant in Connected apps, then revoke it.
- Manual: connect from Claude Code (`claude mcp add --transport http`) and from the MCP Inspector against a dev instance, using both CIMD and DCR.
