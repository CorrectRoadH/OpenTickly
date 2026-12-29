import { adapterOas } from "@kubb/adapter-oas";
import type { UserConfig } from "@kubb/core";
import { parserTs } from "@kubb/parser-ts";
import { pluginClient } from "@kubb/plugin-client";
import { pluginTs } from "@kubb/plugin-ts";

export function websiteApi(input: string, name: string): UserConfig {
  return {
    input,
    output: { path: `../apps/website/src/shared/api/generated/${name}`, clean: true },
    parsers: [parserTs({ extension: { ".ts": ".ts" } })],
    adapter: adapterOas({ integerType: "number" }),
    plugins: [
      pluginTs({ output: { path: "types.gen.ts", mode: "file" }, enum: { type: "inlineLiteral" } }),
      pluginClient({
        output: { path: "sdk.gen.ts", mode: "file" },
        importPath:
          name === "public-track" || name === "public-webhooks"
            ? `../../transport/${name}.ts`
            : "../../transport/index.ts",
        throwOnErrorDefault: false,
      }),
    ],
  };
}
