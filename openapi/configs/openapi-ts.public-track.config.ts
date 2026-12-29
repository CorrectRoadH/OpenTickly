import { defineConfig } from "@hey-api/openapi-ts";

export default defineConfig({
  input: {
    path: "./toggl-track-api-v9.swagger.json",
  },
  output: {
    header: (ctx) => ["/* eslint-disable */", ...ctx.defaultValue],
    path: "../apps/website/src/shared/api/generated/public-track",
  },
});
