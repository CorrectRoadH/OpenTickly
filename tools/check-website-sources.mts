import { execFileSync } from "node:child_process";
import { globSync } from "node:fs";
import { resolve } from "node:path";

// Start at browser entrypoints, so a test import cannot keep a retired screen alive.
const source = resolve("apps/website/src");
const entries = ["main.tsx", "sw.ts", "app/theme-bootstrap.ts"];
const files = execFileSync(
  "vp",
  [
    "exec",
    "tsc",
    "--ignoreConfig",
    "--listFilesOnly",
    "--allowImportingTsExtensions",
    "--noEmit",
    "--jsx",
    "react-jsx",
    "--module",
    "esnext",
    "--moduleResolution",
    "bundler",
    ...entries.map((name) => resolve(source, name)),
  ],
  { encoding: "utf8", maxBuffer: 16 * 1024 * 1024 },
);
const reachable = new Set(
  files
    .trim()
    .split(/\r?\n/)
    .map((file) => resolve(file)),
);
const unused = globSync("**/*.{ts,tsx}", {
  cwd: source,
  exclude: ["test/**", "**/*.test.ts", "**/*.test.tsx", "**/*.d.ts", "shared/api/generated/**"],
}).filter((name) => !reachable.has(resolve(source, name)));
if (unused.length) {
  throw new Error(
    `Unreachable website sources. Check dynamic entrypoints before removing files.\n${unused.sort().join("\n")}`,
  );
}
