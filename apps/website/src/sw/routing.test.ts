import { describe, expect, it } from "vite-plus/test";

import {
  classifyReplayResponse,
  isAppNavigationPath,
  isQueueableMutation,
  resolveQueueOwnership,
} from "./routing.ts";

describe("isAppNavigationPath", () => {
  it.each([
    "/",
    "/m/timer",
    "/login",
    "/workspaces/1/reports/summary",
    "/import",
    "/admin",
    "/oauth/consent",
  ])("serves the app shell for app route %s", (path) => {
    expect(isAppNavigationPath(path)).toBe(true);
  });

  it.each([
    "/api/v9/me",
    "/auth/saml2/login/1",
    "/auth/oidc/callback",
    "/web/v1/session",
    "/reports/api/v3/workspace/1/weekly/time_entries",
    "/insights/api/v1/x",
    "/import/v1/jobs",
    "/admin/v1/users",
    "/webhooks/api/v1/subscriptions",
    "/files/avatars/1.png",
    "/healthz",
    "/readyz",
    "/oauth/authorize",
    "/oauth/token",
    "/oauth/register",
    "/oauth/revoke",
    "/.well-known/oauth-authorization-server",
    "/.well-known/oauth-protected-resource/mcp",
    "/mcp",
  ])("lets server endpoint %s keep its own response", (path) => {
    expect(isAppNavigationPath(path)).toBe(false);
  });

  it.each(["/missing.png", "/sw.js", "/manifest.webmanifest", "/assets/old-chunk.js"])(
    "does not mask unknown file %s with the shell",
    (path) => {
      expect(isAppNavigationPath(path)).toBe(false);
    },
  );
});

describe("isQueueableMutation", () => {
  it.each([
    ["POST", "/api/v9/workspaces/12/time_entries"],
    ["PUT", "/api/v9/workspaces/12/time_entries/99"],
    ["PATCH", "/api/v9/workspaces/12/time_entries/99/stop"],
    ["delete", "/api/v9/workspaces/12/time_entries/99"],
  ])("queues %s %s", (method, path) => {
    expect(isQueueableMutation(method, path)).toBe(true);
  });

  it.each([
    ["GET", "/api/v9/workspaces/12/time_entries"],
    ["POST", "/web/v1/session"],
    ["DELETE", "/web/v1/session"],
    ["POST", "/web/v1/auth/login"],
    ["PUT", "/api/v9/me"],
    ["POST", "/api/v9/workspaces/12/projects"],
    ["POST", "/api/v9/workspaces/12/timesheets/1/2026-01-01/time_entries"],
  ])("never queues %s %s", (method, path) => {
    expect(isQueueableMutation(method, path)).toBe(false);
  });
});

describe("classifyReplayResponse", () => {
  it.each([
    [200, "synced"],
    [204, "synced"],
    [401, "auth-required"],
    [408, "retry-later"],
    [429, "retry-later"],
    [503, "retry-later"],
    [400, "rejected"],
    [403, "rejected"],
    [404, "rejected"],
    [409, "rejected"],
  ] as const)("maps HTTP %d to %s", (status, outcome) => {
    expect(classifyReplayResponse(status)).toBe(outcome);
  });
});

describe("resolveQueueOwnership", () => {
  it("replays only the signed-in account's writes", () => {
    expect(resolveQueueOwnership(7, 7)).toBe("replay");
    expect(resolveQueueOwnership(7, 8)).toBe("keep");
  });

  it("keeps owned writes while nobody is signed in", () => {
    expect(resolveQueueOwnership(7, null)).toBe("keep");
  });

  it("drops untagged ownerless writes so they never replay under another account", () => {
    expect(resolveQueueOwnership(undefined, 7)).toBe("drop");
    expect(resolveQueueOwnership(undefined, 8)).toBe("drop");
    expect(resolveQueueOwnership(undefined, null)).toBe("drop");
  });
});
