# @opentickly/update-worker

Cloudflare Worker behind [`https://update.opentoggl.com/`](https://update.opentoggl.com/). One GET endpoint. Proxies GitHub Releases + serves baked announcements.

## The endpoint

```
GET https://update.opentoggl.com/
  ?version=0.3.1             # client's current version (optional)
  &instanceId=<uuid>         # stable per-instance id (optional; enables DAU)
  &os=linux                  # optional
  &arch=amd64                # optional
  &goVersion=go1.23.4        # optional
  &locale=en-US              # optional
```

Every param is optional. A bare `curl https://update.opentoggl.com/` returns the manifest without any client context.

### Response

```json
{
  "latestVersion": "0.3.1",
  "latestTag": "v0.3.1",
  "updateAvailable": true,
  "releasedAt": "2026-04-16T12:00:00Z",
  "releaseUrl": "https://github.com/CorrectRoadH/OpenTickly/releases/tag/v0.3.1",
  "releaseNotes": "…markdown body of the latest release…",
  "announcements": [
    {
      "id": "welcome-2026-04",
      "title": "…",
      "severity": "info",
      "publishedAt": "…",
      "expiresAt": "…",
      "link": "…",
      "bodyMarkdown": "…"
    }
  ]
}
```

`updateAvailable` is only `true` when the caller passed `?version=...` and it doesn't match `latestVersion` — callers without a version always see `false`.

Successful GitHub responses have a five-minute edge TTL, and a manifest built from a successful fetch has a 60-second TTL. GitHub HTTP errors bypass caching. The fallback still returns HTTP 200 with announcements and an unknown latest version, with `Cache-Control: no-store` so the next request can recover as soon as GitHub is available.

## Publishing a new release

Just **publish a GitHub Release** on [CorrectRoadH/OpenTickly](https://github.com/CorrectRoadH/OpenTickly/releases). That's it — the worker picks it up on the next cache miss. No redeploy needed.

## Publishing an announcement

Announcements aren't in GitHub Releases — they're baked into the Worker at deploy time from `content/announcements/*.md`.

1. Add `content/announcements/<slug>.md` with frontmatter:

   ```markdown
   ---
   id: "freeze-2026-05"
   title: "Scheduled maintenance May 3rd"
   severity: "warning" # info | warning | critical
   publishedAt: "2026-05-01"
   expiresAt: "2026-05-04" # optional
   link: "https://status.opentoggl.com/..." # optional
   ---

   …markdown body…
   ```

2. Commit + push to `main`. GitHub Actions (`.github/workflows/update-worker-deploy.yml`) redeploys.
3. Expired announcements are filtered out at request time.

## Env / bindings

- `GITHUB_REPO` — `owner/repo` the Worker proxies releases from. Default `CorrectRoadH/OpenTickly`.
- `GITHUB_TOKEN` (optional secret) — only needed if the 60/hr unauthenticated rate limit becomes an issue. Set it as a secret on `opentoggl-update-worker` in the Cloudflare dashboard.
- `UPDATE_REQUESTS` — Analytics Engine dataset binding for DAU. `recordUpdateRequest` is a no-op if the binding is ever removed.

## Analytics (when enabled)

One data point per request with a valid `instanceId` + `version`. Schema (see `src/analytics.ts`):

```
index1 = instance_id
blob1  = version
blob2  = go_version
blob3  = os
blob4  = arch
blob5  = locale
blob6  = country (CF-derived)
```

Example query via the Cloudflare Analytics API:

```sql
SELECT blob1 AS version, COUNT(DISTINCT index1) AS instances
FROM opentoggl_update_requests
WHERE timestamp > NOW() - INTERVAL '1' DAY
GROUP BY version
ORDER BY instances DESC
```

## Deploying

Auto: push to `main` with changes under `apps/update-worker/**` → GHA workflow redeploys.

From the repository root:

| Command                                         | Purpose                                                                           |
| ----------------------------------------------- | --------------------------------------------------------------------------------- |
| `vp run update-worker#dev`                      | Run locally with Vite and Cloudflare's local Worker runtime                       |
| `vp run update-worker#build`                    | Generate announcements and build into `apps/update-worker/.cloudflare/output/v1/` |
| `vp run update-worker#deploy --dry-run`         | Validate the production deployment locally                                        |
| `vp run update-worker#deploy:staging --dry-run` | Validate the staging deployment locally                                           |
| `vp run update-worker#deploy`                   | Deploy to production                                                              |
| `vp run update-worker#deploy:staging`           | Deploy to staging                                                                 |

Dry runs require no Cloudflare credentials. CI authenticates deployments with
`CLOUDFLARE_API_TOKEN` and `CLOUDFLARE_ACCOUNT_ID`, and requires
`SENTRY_AUTH_TOKEN` to upload production source maps. The production custom
domain is managed in the Cloudflare dashboard. CI checks the Worker name and
version ID in the deployment result before testing the production URL.

The production deploy selects the `worker-production` mode. The staging mode
selects its own Worker and Analytics Engine dataset. Local development and the
default build omit the analytics binding.

## Layout

```
apps/update-worker/
  src/
    index.ts             single GET handler
    github.ts            releases fetch + CF edge cache
    manifest.ts          combines releases + announcements
    content.ts           reads baked announcements
    content.generated.ts AUTO-GENERATED (do not edit)
    analytics.ts         best-effort AE write
    validation.ts        zod schema for query params
    types.ts             response shape
  content/announcements/ *.md — published at deploy
  scripts/build-content.mjs   bakes announcements → content.generated.ts
  test/                  vitest
  cloudflare.config.ts
```
