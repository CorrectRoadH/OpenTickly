import { cloudflare } from "@cloudflare/vite-plugin";
import { defineConfig } from "vite-plus";
import { sentryBuild } from "../../tools/sentry-build.ts";

export default defineConfig(({ command, mode }) => {
  const sentry = sentryBuild("update", "opentickly-update");
  const nonProductionModes = new Set(["development", "preview", "test"]);

  return {
    plugins: [cloudflare(), ...sentry.plugins],
    define: {
      __SENTRY_UPDATE_RELEASE__: JSON.stringify(sentry.release),
      __SENTRY_UPDATE_PRODUCTION__: JSON.stringify(
        command === "build" && !nonProductionModes.has(mode),
      ),
    },
    build: {
      sourcemap: "hidden",
      minify: true,
      rollupOptions: { output: { entryFileNames: "index.js" } },
    },
  };
});
