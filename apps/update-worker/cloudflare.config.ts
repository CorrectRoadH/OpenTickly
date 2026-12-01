import { bindings, defineConfig } from "cf/config";

export default defineConfig(({ mode }) => {
  const staging = mode === "staging";
  const dataset = staging ? "opentoggl_update_requests_staging" : "opentoggl_update_requests";

  return {
    worker: {
      name: staging ? "opentoggl-update-worker-staging" : "opentoggl-update-worker",
      entrypoint: "./src/index.ts",
      compatibilityDate: "2025-04-01",
      compatibilityFlags: ["nodejs_compat"],
      observability: { enabled: true },
      // The production Custom Domain is managed in the Cloudflare dashboard.
      env: {
        GITHUB_REPO: bindings.text("CorrectRoadH/OpenTickly"),
        ...(staging || mode === "worker-production"
          ? { UPDATE_REQUESTS: bindings.analyticsEngineDataset({ name: dataset }) }
          : {}),
      },
    },
  };
});
