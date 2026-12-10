# Built-in MCP server

OpenTickly exposes a Streamable HTTP MCP endpoint at `https://your-instance.example/mcp`. It is served by the same backend as the Track API. There is no separate process or database connection to configure.

MCP clients that support OAuth (claude.ai, ChatGPT, Cursor, Claude Code, the MCP Inspector) only need the URL: they discover OpenTickly's authorization server, open a browser for sign-in and consent, and receive tokens limited to `/mcp`. Approved apps appear in Profile → Connected apps, where they can be revoked. Scopes: `time:read` for the read-only tools, `time:write` for tools that change time entries or the timer. See [oauth.md](oauth.md) for the full protocol.

Clients without OAuth can use the API token from Profile → API Token as a bearer token in the `Authorization` header; it grants both scopes. HTTP Basic authentication with the API token as username and the literal password `api_token` also works. Every MCP request is authenticated independently. Password and browser session authentication are not accepted. Use HTTPS when connecting over a network.

For example, configure an MCP client with URL `https://your-instance.example/mcp` and an `Authorization: Bearer <API_TOKEN>` header. Keep the token in the client's secret store or an environment variable, not in a committed config file. Each team member should use their own token.

The endpoint supports Streamable HTTP over `POST` with JSON responses. It is stateless; `GET` and `DELETE` return 405. A client does not need to retain an MCP session ID.

## Tools

| Tool | Purpose |
| --- | --- |
| `list_workspaces` | List accessible workspaces. |
| `list_projects` | List projects in a workspace. |
| `list_clients` | List clients in a workspace. |
| `list_tags` | List tags in a workspace. |
| `list_time_entries` | List the caller's entries between two dates (`YYYY-MM-DD`). |
| `get_current_timer` | Get the caller's running entry, or `null`. |
| `create_time_entry` | Record a completed entry with a specified start time and duration. |
| `start_timer` | Start a timer in a workspace, optionally linked to a project. |
| `stop_timer` | Stop the caller's running timer. `entry_id` and `workspace_id` are optional; without them the current timer is stopped, and the call fails with `no running timer` if none is running. |
| `update_time_entry` | Update an entry by workspace and entry ID. Optional fields: `description`, `project_id`, `start` (RFC3339 with timezone), `duration_seconds`. Only the fields you pass are changed. |
| `delete_time_entry` | Delete an entry by workspace and entry ID. Marked as a destructive tool. |

To record past work, call `create_time_entry` with `workspace_id`, `description`, `start` (an RFC3339 timestamp including a timezone, such as `2026-12-08T09:30:00+01:00`), and a positive `duration_seconds` (for example, `5400` for 90 minutes). Add `project_id` when the entry belongs to a project. OpenTickly stores the completed entry for the authenticated user; the stop time is calculated from the start and duration. This does not start or stop the current timer.

Every tool declares an `outputSchema` and returns `structuredContent` that matches it (the same JSON is also sent as text content for clients that ignore structured output). Lists are wrapped in an object: `list_workspaces` returns `{"workspaces": [...]}`, and likewise `projects`, `clients`, `tags` and `time_entries`. `get_current_timer` returns `{"time_entry": null}` when nothing is running. Create, start, update and stop return the time entry; `delete_time_entry` returns `{"deleted": true, "workspace_id": ..., "entry_id": ...}`. Entries and other objects carry the fields an agent needs, not every field of the Track API model. Tools set `openWorldHint=false`; `update_time_entry` and `stop_timer` are marked idempotent.

Tool calls are passed to the existing Track v9 routes with the caller's API token. Workspace membership, project visibility, and time-entry ownership are enforced by those routes. MCP does not grant any additional permission. API errors are returned as MCP tool errors.

The HTTP transport is defined by MCP rather than the OpenTickly REST OpenAPI documents. The tools above are the supported contract for this endpoint.
