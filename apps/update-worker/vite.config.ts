import { cloudflare } from "@cloudflare/vite-plugin";
import { defineConfig } from "vite-plus";
import { sentryBuild } from "../../tools/sentry-build.ts";

export default defineConfig(({ command }) => {
  const bundleDir = ".cloudflare/output/v1/workers/default/bundle";
  const sentry = sentryBuild("update", "opentickly-update", bundleDir);

  return {
    plugins: [cloudflare(), ...sentry.plugins],
    define: {
      __SENTRY_UPDATE_RELEASE__: JSON.stringify(sentry.release),
      __SENTRY_UPDATE_PRODUCTION__: JSON.stringify(command === "build"),
    },
    build: {
      sourcemap: "hidden",
      minify: true,
      rollupOptions: { output: { entryFileNames: "index.js" } },
    },
  };
});
