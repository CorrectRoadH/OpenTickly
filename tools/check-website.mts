import { createRequire } from "node:module";
import { readFileSync, readdirSync } from "node:fs";
import { resolve } from "node:path";
import { gzipSync } from "node:zlib";

// Check installed versions after catalog resolution and peer overrides.
const versions = new Set<string>();
for (const workspace of ["apps/website", "apps/landing", "packages/web-ui"]) {
  const load = createRequire(resolve(workspace, "package.json"));
  for (const name of ["react", "react-dom"]) {
    const { version } = load(`${name}/package.json`);
    console.log(workspace, name, version);
    versions.add(version);
  }
}
if (versions.size !== 1) throw new Error("React and React DOM must resolve to one version");

const assets = "apps/website/dist/assets";
const chunks = readdirSync(assets).filter((file) => file.endsWith(".js"));
if (!chunks.length) throw new Error("No website JavaScript assets found");
let total = 0;
for (const file of chunks) {
  const size = gzipSync(readFileSync(resolve(assets, file)), { level: 9 }).length;
  if (size > 160 * 1024) throw new Error(`${file} exceeds 160 KiB gzip (${size} bytes)`);
  total += size;
}
console.log(`Website JavaScript: ${chunks.length} chunks, ${total} bytes gzipped`);
if (total > 1900 * 1024) throw new Error("Website JavaScript exceeds 1900 KiB gzip");
