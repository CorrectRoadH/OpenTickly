# Instance-level OpenID Connect single sign-on

## Scope and trust boundary

The instance administrator may configure one OpenID Connect provider for the
whole instance (for example Google, Authentik, Keycloak). This is distinct from
workspace-scoped SAML (`docs/sso-security`): a workspace admin is not trusted to
authenticate arbitrary accounts, but the instance admin already owns every
account on the instance, so an instance-level provider is an authority the
operator chose for everyone.

Consequences of that trust boundary:

- The identity key is `(issuer, sub)`. Email is never the key for an existing
  binding.
- A verified email (`email_verified = true`) **may** link the identity to an
  existing local account with the same address. This is the one place where
  email-based linking is allowed, because the instance admin vouched for the
  provider. Unverified emails never link or provision.
- Accounts with TOTP enabled cannot link by email. Instance administrators
  remain protected by default. An operator may opt in for administrators by
  setting both OPENTOGGL_OIDC_AUTO_LINK_ISSUER and OPENTOGGL_OIDC_AUTO_LINK_CLIENT_ID
  to the exact HTTPS issuer and client ID configured on the instance. Only
  trust a provider that verifies ownership of the asserted email. A verified
  address from this client can grant access to the corresponding administrator.
  Domain filters still apply. Require the same provider and revision under
  the transaction lock. Never replace a binding or change a role, password,
  membership or account ID. No signup or auto-provisioning is necessary.
  Removing these settings prevents new administrator links after restart and
  leaves existing bindings intact. Workspace SAML cannot use this policy.
- A login through an existing binding does not ask for the account's TOTP code.
  The provider is the authority for that login, including its own second factor.
- New accounts are created only when `auto_provision` is on. Provisioning
  bypasses the registration policy: the provider, not an open signup form, is
  the gate. Provisioned users get a random local password and can set a known
  one through the password-reset flow.
- `allowed_email_domains` (optional) restricts linking and provisioning to those
  domains. An empty list allows any verified email.
- `auto_provision` with an empty `allowed_email_domains` lets every user of the
  provider create an account, which on a public provider (Google, GitHub) means
  anyone, even while registration is closed. Saving that combination requires
  the explicit `allow_any_email_domain` confirmation; without it the save is
  rejected with 400. The admin UI shows the warning next to the confirmation.
- Configuration lives in the database (`instance_admin_oidc_config`), edited at
  runtime through the admin API, never through environment variables.

## Persistent model

- `instance_admin_oidc_config` is a singleton row: `enabled`, `provider_name`,
  `issuer_url`, `client_id`, `client_secret_ciphertext bytea`,
  `allowed_email_domains text[]`, `auto_provision`, `allow_any_email_domain`,
  `revision`, `updated_at`. Every saved change increments
  `revision`; a save whose `revision` does not match the stored one is rejected
  with 409. Changing `issuer_url` or `client_id` deletes every OIDC binding in
  the same transaction, because subjects are only meaningful per client.
- `identity_oidc_bindings`: `issuer`, `subject`, `user_id`, `created_at`.
  Primary key `(issuer, subject)`, unique `user_id` (one instance identity per
  user). No ID tokens, access tokens or refresh tokens are persisted.
- `issuer_url` is stored exactly as entered apart from surrounding whitespace.
  OpenID Connect compares the issuer as an exact string, and some providers
  (Authentik) publish an issuer that ends with `/`, so a trailing slash is
  significant and is never stripped.
- The client secret is encrypted at rest with AES-256-GCM. The key is
  `OPENTOGGL_OIDC_ENCRYPTION_KEY` (standard base64 of 32 bytes, generated with
  `openssl rand -base64 32`) and must be backed up with the database. Saving a
  client secret without the key is rejected with 400. When a secret is stored
  and the key is missing or is not the key that sealed it, the server refuses
  to start and names the variable.

## Admin API

- `GET /admin/v1/sso/oidc` returns the config, with `client_secret_configured`
  instead of the secret, plus the derived `redirect_url`
  (`{site_url}/auth/oidc/callback`) and `login_url` (`/auth/oidc/login`) the
  admin pastes into the provider.
- `PUT /admin/v1/sso/oidc` takes `revision`, `enabled`, `provider_name`,
  `issuer_url`, `client_id`, optional `client_secret` (omitted or empty keeps the
  stored one), `allowed_email_domains`, `auto_provision`,
  `allow_any_email_domain`. Enabling requires an
  HTTPS issuer, a client ID, a stored secret and an HTTPS Site URL (the Secure
  browser cookie and the provider redirect both need HTTPS); otherwise 400.
- `POST /admin/v1/sso/oidc/test` runs provider discovery for the issuer in the
  request body and reports the endpoints found, so the admin can validate the
  issuer before enabling. A failure answers with a fixed message per failure
  class (target network not allowed, endpoint not HTTPS, metadata unavailable);
  the underlying network error is only logged, never returned.

## Outbound requests to the provider

Discovery, the token exchange and every JWKS fetch use the SSRF-hardened
`safehttp` client: loopback, private, link-local (including cloud metadata) and
CGNAT targets are refused, redirects are not followed, and each request has a
timeout. The discovered `authorization_endpoint`, `token_endpoint` and
`jwks_uri` must be `https://` URLs or the provider is rejected.

A self-hosted provider on a private network (Authentik or Keycloak on the LAN)
needs the operator opt-in `OPENTOGGL_OIDC_ALLOW_PRIVATE_TARGETS=true`. It only
lifts the network-range check for OIDC; HTTPS is still required.

Provider metadata is cached per configuration revision, so any saved change
discards the cached provider. The cache never holds a lock across a network
request.

ID tokens must be signed with an asymmetric algorithm: RS256, RS384, RS512,
ES256, ES384, ES512, PS256, PS384, PS512 or EdDSA. Symmetric (`HS*`) and
unsigned tokens are rejected.

Admin routes keep the existing instance-admin middleware (instance admin
session required).

## Browser flow

- `GET /web/v1/auth/sso-providers` is public and tells the login page whether
  instance OIDC is enabled, the display name and the login path.
- `GET /auth/oidc/login` starts an authorization-code flow with PKCE (S256) and a
  nonce. State is a 256-bit random ID stored in Redis for ten minutes with the
  nonce, PKCE verifier, config revision and a hash of a browser secret that is
  set as an HttpOnly, Secure, SameSite=Lax cookie scoped to `/auth/oidc/`.
- `GET /auth/oidc/callback` requires the cookie and first checks it against the
  stored browser hash without consuming the state, so a request that lacks the
  victim's cookie cannot burn an in-flight login. Only then it consumes the
  state atomically (GETDEL), exchanges the code, verifies the ID token signature, audience,
  expiry and nonce through the discovered JWKS, then calls the identity service.
  Any failure redirects to `/login?sso_error=<code>`; codes are
  `invalid_callback`, `configuration_changed`, `verification_failed`,
  `account_not_found`, `email_not_allowed`, `email_unverified`,
  `identity_taken`, `link_not_allowed`, `unavailable`.
- Success issues a normal session cookie and redirects to `/`. The session shell
  creates the default organization and workspace for provisioned users exactly
  as it does for a locally registered user.

## Transaction boundary

The identity PostgreSQL OIDC repository owns one transaction per login: lock the
OIDC config row (`FOR SHARE`, must still be enabled with the same issuer and revision), look
up the binding, otherwise lock the email-matched user (refusing an administrator without operator opt-in or
an account with TOTP enabled) or insert the new user,
insert the binding, lock and validate the user (`CanAuthenticate`), write the
session. Email collisions and binding collisions roll back and map to
`identity_taken`.
