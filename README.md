[中文](README.zh-CN.md)

<p align="center">
  <img src="apps/website/public/favicon.svg" alt="OpenTickly icon" width="72" height="72">
</p>

# OpenTickly

[![PostgreSQL](https://img.shields.io/badge/Database-PostgreSQL-336791)](https://www.postgresql.org/)
[![Docker](https://img.shields.io/badge/Docker-Compose-blue)](https://docs.docker.com/compose/)
[![License: AGPL v3](https://img.shields.io/badge/License-AGPL%20v3-blue.svg)](https://www.gnu.org/licenses/agpl-3.0)
<a href="https://hellogithub.com/repository/CorrectRoadH/OpenTickly" target="_blank"><img src="https://api.hellogithub.com/v1/widgets/recommend.svg?rid=ed2a1407789746bf91a1999f785f477c&claim_uid=LlcmQNh12ZgD6sW&theme=small" alt="Featured｜HelloGitHub" /></a>

![Tell your AI what you did and it becomes time blocks; ask where the week went and it adds them up; then a comparison with Toggl](promo/opentickly.en.webp)

OpenTickly is a free, private-first, AI-friendly alternative to Toggl.

Toggl is a great product, but it's expensive and your data doesn't really belong to you. Its API is also limited to 30 requests per hour, which an AI agent can use up in a minute.

OpenTickly works like Toggl, so you can move your data over and back again without losing anything. Your workflows and habits stay the same. It's just cheaper, more private, and friendlier to AI.

![Screenshot](apps/landing/public/hero/opentickly-calendar-view.webp)

## AI Integration

### Built-in MCP server

OpenTickly includes a [Model Context Protocol (MCP)](https://modelcontextprotocol.io/) server at `https://your-instance.example/mcp` (Streamable HTTP). It ships with every OpenTickly deployment from the normal [self-hosting instructions](https://opentoggl.com/docs/self-hosting); no separate MCP package, container, or server configuration is needed.

**Connect with OAuth (recommended).** Clients that support OAuth, such as Claude Code, claude.ai, ChatGPT, Cursor, and the MCP Inspector, only need the URL:

1. Add `https://your-instance.example/mcp` as a remote MCP server, without any headers. In Claude Code: `claude mcp add --transport http opentickly https://your-instance.example/mcp`, then run `/mcp` to sign in.
2. The client opens your browser. Sign in to OpenTickly and approve the requested access.
3. The app now appears in **Profile → Connected apps**, where you can revoke it at any time.

OAuth tokens only work at `/mcp`. Scopes are `time:read` for the read tools and `time:write` for the tools that change time entries or the timer. On a self-hosted instance, an admin must set an HTTPS **Site URL** in **Instance Admin → Config** first; without it, OAuth is unavailable and `/mcp` only accepts API tokens.

**Connect with an API token.** For clients without OAuth, copy your token from your avatar menu → **Profile** → **API Token** and send it as `Authorization: Bearer <YOUR_API_TOKEN>`. Keep the token in your client's secret store or an environment variable, not in a committed config file.

Use HTTPS when accessing the endpoint over a network. Each person should connect with their own account. MCP calls run with that user's existing OpenTickly permissions: workspace membership, project visibility, and time-entry ownership are enforced by the same API routes used by other clients. The MCP server does not grant admin access or bypass workspace permissions.

| MCP tool            | What it does                                                |
| ------------------- | ----------------------------------------------------------- |
| `list_workspaces`   | List accessible workspaces.                                 |
| `list_projects`     | List projects in a workspace.                               |
| `list_clients`      | List clients in a workspace.                                |
| `list_tags`         | List tags in a workspace.                                   |
| `list_time_entries` | List your own entries between two dates.                    |
| `get_current_timer` | Get your running timer.                                     |
| `create_time_entry` | Record completed work with a start time and duration.       |
| `start_timer`       | Start a timer, optionally linked to a project.              |
| `stop_timer`        | Stop your running timer (or a specific entry).              |
| `update_time_entry` | Change an entry's description, project, start, or duration. |
| `delete_time_entry` | Delete a time entry.                                        |

[MCP setup and tool details](docs/mcp/README.md) · [OAuth details](docs/mcp/oauth.md) · [Client setup guides](https://opentoggl.com/docs/ai-integration)

### toggl-cli

You can also use OpenTickly with [`toggl-cli`](https://github.com/CorrectRoadH/toggl-cli) so your AI agent can track, organize, and review your time. Combine it with the Lyubishchev time-tracking method to see where your day actually goes.

Read the full docs [here](https://opentoggl.com/docs/ai-integration).

## Self-Hosting

Run it with Docker Compose on your own server or NAS: CasaOS/ZimaOS, Synology, TrueNAS, Unraid, and more.

[Read the self-hosting docs](https://opentoggl.com/docs/self-hosting)

[![Deploy on Zeabur](https://zeabur.com/button.svg)](https://zeabur.com/templates/0272TO)

### Unraid

There's an Unraid template at `templates/opentickly.xml`. It doesn't include a database, so set up PostgreSQL and Redis containers first, then fill in `DATABASE_URL` and `REDIS_URL` in the template.

<details>
<summary>Maintainers: updating the Community Apps listing</summary>

Files: `ca_profile.xml` (repository profile), `templates/opentickly.xml` (Docker template). The icon is `apps/website/public/favicon.svg`, referenced by its raw URL.

1. `TemplateURL` must point at the raw GitHub URL of `templates/opentickly.xml`.
2. `ca_profile.xml` must stay in the repository root with a non-empty `Profile`.
3. The image in the template must match the published Docker image.
4. Validate the XML locally:

   ```sh
   xmllint --noout ca_profile.xml templates/opentickly.xml apps/website/public/favicon.svg
   ```

5. Run **Validate** and **Scan** in the Community Apps submit flow.

</details>

## Mobile PWA Support

There's no mobile app yet, but on iOS and Android you can add the web app to your home screen and use it like one (PWA).

## Desktop Apps

[OpenTickly for Mac](https://github.com/flowdee/opentickly-app) is a free, community-maintained macOS app for self-hosted OpenTickly. Connect it to your instance with an API token, start or resume a timer, and see elapsed time in your menu bar or Dock. [Download the latest Mac release](https://github.com/flowdee/opentickly-app/releases/latest).

Would you use OpenTickly on Windows? [Add a 👍 to the Windows desktop app issue](https://github.com/flowdee/opentickly-app/issues/1). For another desktop platform, please [open a separate issue](https://github.com/flowdee/opentickly-app/issues/new) and tell us which operating system you use.

## Roadmap

- [x] Same API as Toggl Track v9 and Reports v3
- [ ] Every feature of the Toggl Track web app
- [x] Installable mobile web app that works offline

## Get Started

- Try the demo: [track.opentoggl.com](https://track.opentoggl.com)
- [Getting started](https://opentoggl.com/docs/getting-started)
- [Move from Toggl](https://opentoggl.com/docs/migrate-from-toggl)
- [toggl-cli](https://github.com/CorrectRoadH/toggl-cli)

## Acknowledgments

OpenTickly's design is inspired by [Toggl](https://toggl.com). We keep it compatible with Toggl so you can keep the way you already work.

We also thank [Linux Do](https://linux.do) for their support and feedback during the project's early development.
