import { pluginReactQuery } from "@kubb/plugin-react-query";
import { pluginZod } from "@kubb/plugin-zod";
import { websiteApi } from "./kubb.ts";

const config = websiteApi("./opentoggl-admin.openapi.json", "admin");
const include = [{ type: "operationId" as const, pattern: "get-instance-health" }];
export default {
  ...config,
  plugins: [
    ...(config.plugins ?? []),
    pluginReactQuery({ include, hooks: true, suspense: false, output: { path: "queries.gen.ts", mode: "file" } }),
    pluginZod({ include, output: { path: "schemas.gen.ts", mode: "file" } }),
  ],
};
