import { profileAssets } from "./sentry-profile-assets.ts";
import { execFileSync } from "node:child_process";
import { sentryVitePlugin } from "@sentry/vite-plugin";

function gitSha() {
  try {
    return execFileSync("git", ["rev-parse", "HEAD"], {
      encoding: "utf8",
      stdio: ["ignore", "pipe", "ignore"],
    }).trim();
  } catch {
    return "";
  }
}
export function sentryBuild(component: "web" | "landing" | "update", project: string) {
  const sha = process.env.SOURCE_SHA || process.env.GITHUB_SHA || gitSha();
  if (sha && !/^[a-f0-9]{40}$/.test(sha))
    throw new Error("Sentry build requires a full source SHA");
  const release = sha ? `${component}@${sha}` : "";
  return {
    release,
    plugins: [
      ...(component === "update" ? [] : [profileAssets(release)]),
      ...(component === "web"
        ? [
            {
              name: "sentry-build-identity",
              generateBundle() {
                this.emitFile({
                  type: "asset" as const,
                  fileName: "sentry-release.json",
                  source: JSON.stringify({ release }),
                });
              },
            } satisfies import("vite").Plugin,
          ]
        : []),
      sentryVitePlugin({
        org: "instaai",
        project,
        authToken: process.env.SENTRY_AUTH_TOKEN,
        release: { name: release, create: Boolean(process.env.SENTRY_AUTH_TOKEN) },
        sourcemaps: {
          upload: !!process.env.SENTRY_AUTH_TOKEN,
          delete: true,
        },
        telemetry: false,
      }),
    ],
  };
}
