# Account two-factor authentication (TOTP)

Scope: issue #158, phase 1. Local-password accounts can protect web login with
an RFC 6238 TOTP authenticator and single-use recovery codes. Passkeys/WebAuthn
are a later, separate change and must not be pre-modelled here.

## Trust model

- TOTP is a second factor for **local password login** only. It is checked after
  the password succeeds and before any session is issued.
- Federated logins (instance OIDC SSO, workspace SAML SSO) are authenticated by
  the identity provider, which owns MFA policy for that path. They do not ask for
  TOTP.
- API tokens are already a bearer secret independent from the password; Basic
  `<api_token>:api_token` keeps working. Basic `<email>:<password>` on the public
  Toggl-compatible API is **rejected** for a user with 2FA enabled (403, message
  tells the client to use the API token), because it would bypass the second
  factor.
- Email verification and password reset never disable 2FA and never issue a
  session for a 2FA user without the second factor. Full-session revocations
  (password reset and SSO unlink) also delete any pending 2FA login challenges
  for the user.
- Enabling 2FA revokes every other session of the user (the current session
  stays). Disabling 2FA or regenerating recovery codes does not revoke sessions.
- Accounts with an unknown random password (created through SSO) must set a
  password through the existing reset flow before managing 2FA, as with SAML
  unlink.

## Secrets and storage

- Library: `github.com/pquerna/otp` (`totp`), SHA-1, 6 digits, 30 s period
  (authenticator-app defaults). Secret is 20 random bytes. Issuer `OpenTickly`,
  account name = user email. Validation accepts skew of ±1 step.
- Replay protection: the matched time step is stored as `last_used_step`; a code
  whose step is `<=` that value is rejected even if otherwise valid.
- The TOTP secret is encrypted at rest with AES-256-GCM (Go stdlib), random
  12-byte nonce prepended to the ciphertext, additional data = decimal user ID.
  The key comes from `OPENTOGGL_TOTP_ENCRYPTION_KEY`: standard base64 encoding of
  exactly 32 bytes (`openssl rand -base64 32`). The key is never stored in the
  database.
- Key absent: the backend starts, 2FA status reports `available: false`, and
  setup returns `two_factor_unavailable` (503). If the key is absent but any user
  has 2FA enabled, startup fails with an explicit error (otherwise those users
  could never log in). A malformed key is always a startup error. A key that
  cannot decrypt a stored secret is an internal error at verification time,
  logged without secret material. Key rotation is out of scope.
- Recovery codes: 10 codes, each 10 characters from the lowercase Crockford
  base32 alphabet (`0123456789abcdefghjkmnpqrstvwxyz`) displayed as `xxxxx-xxxxx`.
  Input is normalized by removing spaces/hyphens and lowercasing. They are
  stored as SHA-256 hex (high-entropy random values do not need a slow hash).
  A used code is marked `used_at` and can never be reused. Regenerating replaces
  the whole set. Plain codes are returned only once, in the enable/regenerate
  response.

## Persistent model

One new goose migration (next number after the current latest) plus the
`apps/backend/db/schema/latest.sql` snapshot:

- `identity_user_totp`: `user_id bigint primary key references identity_users
  on delete cascade`, `secret_ciphertext bytea not null`, `enabled_at
  timestamptz null` (null = pending enrollment), `last_used_step bigint null`,
  `created_at`, `updated_at timestamptz not null default now()`.
- `identity_user_recovery_codes`: `user_id bigint references identity_users on
  delete cascade`, `code_hash text not null`, `used_at timestamptz null`,
  `created_at`; primary key `(user_id, code_hash)`.
- `identity_two_factor_challenges`: `token_hash text primary key` (SHA-256 hex of
  the random challenge token), `user_id bigint references identity_users on
  delete cascade`, `failed_attempts int not null default 0`, `expires_at
  timestamptz not null`, `created_at`; index on `user_id`.

2FA is enabled iff a `identity_user_totp` row has non-null `enabled_at`.

## Login flow

1. `POST /web/v1/auth/login` validates email and password exactly as today.
   - No 2FA: unchanged, `200 SessionBootstrap` + session cookie.
   - 2FA enabled: `202 TwoFactorChallenge` `{challenge_token, expires_at,
     methods: ["totp","recovery_code"]}`, **no session cookie**. The token is 32
     random bytes, base64url, valid 5 minutes. Creating a challenge deletes that
     user's expired challenges and caps active challenges to at most 5 newest
     per user (evicting older ones).
2. `POST /web/v1/auth/login/two-factor` `{challenge_token, method: "totp" |
   "recovery_code", code}`.
   - Success: delete the challenge, record the TOTP step or consume the recovery
     code, issue the session — all in one transaction — and return `200
     SessionBootstrap` + cookie.
   - Wrong code: increment `failed_attempts`; at 5 failures the challenge is
     deleted. Response `401 invalid_two_factor_code`.
   - Unknown/expired/exhausted challenge: `401 two_factor_challenge_expired`; the
     client returns to the password step.
   - The user state is rechecked (active, still 2FA-enabled) at completion.
3. Rate limiting returns `429 rate_limited` on:
   - `POST /web/v1/auth/login` (per-IP and per-account identifier) to throttle
     credential stuffing and challenge minting.
   - `POST /web/v1/auth/login/two-factor` (per-IP and per-challenge token hash)
     to throttle second-factor verification attempts.
   - `POST /web/v1/me/two-factor/{setup,enable,disable,recovery-codes}` (per-IP
     and per-user/session) to throttle password and TOTP guessing from a stolen
     session.

## Account management API (authenticated session)

All under `openapi/opentoggl-web.openapi.json`; generated Go and TS clients are
the only types used. Password checks reuse the existing password verifier;
wrong password is `403 invalid_password`.

- `GET /web/v1/me/two-factor` → `TwoFactorStatus {available, enabled,
  enabled_at?, recovery_codes_remaining}`.
- `POST /web/v1/me/two-factor/setup` `{password}` → `TwoFactorSetup {secret,
  otpauth_uri}`. Starts or restarts pending enrollment (new secret replaces any
  pending one). `409 two_factor_already_enabled` if enabled.
- `POST /web/v1/me/two-factor/enable` `{code}` → `TwoFactorRecoveryCodes
  {recovery_codes: string[]}`. Verifies the code against the pending secret,
  sets `enabled_at` and `last_used_step`, creates recovery codes, revokes other
  sessions. `409` if no pending enrollment or already enabled; `400
  invalid_two_factor_code` on a wrong code.
- `POST /web/v1/me/two-factor/disable` `{password}` → `204`. Deletes the TOTP row,
  recovery codes and challenges.
- `POST /web/v1/me/two-factor/recovery-codes` `{password}` →
  `TwoFactorRecoveryCodes`. `409 two_factor_not_enabled` if disabled.

## Frontend

- Profile/security settings gets a "Two-factor authentication" section: status,
  enable flow (password → QR code rendered client-side from `otpauth_uri` plus
  the copyable secret → 6-digit confirmation → recovery codes shown once with
  copy/download and an explicit "I saved them" close), regenerate recovery codes
  (password), disable (password). When `available` is false the section explains
  that the administrator must set `OPENTOGGL_TOTP_ENCRYPTION_KEY`.
- Login page: a `202` switches the form to a code step (6-digit input,
  autocomplete `one-time-code`), with a toggle to enter a recovery code instead
  and a way back to the password step. Expired challenge returns to the password
  step with a message. All strings go through the existing i18n catalogs.
- Dialog/step state stays inside the owning component (AGENTS rerender rules).

## Self-hosting

`.env.example` and the self-hosting docs list `OPENTOGGL_TOTP_ENCRYPTION_KEY`
as optional; without it 2FA cannot be enabled. Losing the key locks out 2FA
users; operators back it up with the database.

## Non-goals (phase 1)

Passkeys/WebAuthn, workspace- or instance-enforced 2FA, admin reset of a user's
2FA, remembered devices, SMS/email codes, key rotation.

## Acceptance

- Go tests: crypto round trip and tampered ciphertext; TOTP verify with skew and
  replay rejection; recovery-code normalization and single use; repository
  transactions against PostgreSQL; service flows (setup → enable → login
  challenge → TOTP / recovery code → session; wrong code lockout after 5;
  expired challenge; disable; regenerate; Basic email:password rejected and API
  token accepted for a 2FA user; startup check with missing key).
- Frontend unit tests for the login code step and the settings section.
- Playwright E2E against the real runtime: enable 2FA from settings, log out,
  log in with a TOTP code, log in with a recovery code, disable 2FA.
