import { copyFile, glob, mkdir, mkdtemp, rm, writeFile } from "node:fs/promises";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { Writable } from "node:stream";
import { finished } from "node:stream/promises";
import { fileURLToPath } from "node:url";
import { expect, it } from "vite-plus/test";
import serveConfig from "../../serve.json";

async function requestAsset(publicDir: string, url: string) {
  let reply: { status: number; headers: Record<string, string> } | undefined;
  const response = Object.assign(
    new Writable({
      write(_chunk, _encoding, callback) {
        callback();
      },
    }),
    {
      writeHead(status: number, headers: Record<string, string>) {
        reply = { status, headers };
      },
    },
  );
  const require = createRequire(import.meta.url);
  const requireFromServe = createRequire(require.resolve("serve/package.json"));
  const handle: (
    request: { url: string; headers: Record<string, string> },
    destination: typeof response,
    config: typeof serveConfig & { public: string },
  ) => Promise<void> = requireFromServe("serve-handler");
  const responseFinished = finished(response);
  await handle({ url, headers: { accept: "*/*" } }, response, {
    ...serveConfig,
    public: publicDir,
  });
  await responseFinished;
  return reply;
}

it("does not cache a missing JavaScript chunk as immutable", async () => {
  const publicDir = await mkdtemp(join(tmpdir(), "tickly-landing-assets-"));
  try {
    const landingPublic = join(dirname(fileURLToPath(import.meta.url)), "../../public");
    for await (const errorPage of glob("404.html", { cwd: landingPublic })) {
      await copyFile(join(landingPublic, errorPage), join(publicDir, errorPage));
    }
    await mkdir(join(publicDir, "assets"));
    await writeFile(join(publicDir, "assets/current-test.js"), "export {};\n");

    expect(await requestAsset(publicDir, "/assets/retired-test.js")).toMatchObject({
      status: 404,
      headers: { "Cache-Control": "no-store" },
    });
    expect(await requestAsset(publicDir, "/assets/current-test.js")).toMatchObject({
      status: 200,
      headers: {
        "Cache-Control": "public, max-age=31536000, immutable",
        "X-Content-Type-Options": "nosniff",
        "X-Frame-Options": "SAMEORIGIN",
        "Referrer-Policy": "strict-origin-when-cross-origin",
      },
    });
  } finally {
    await rm(publicDir, { recursive: true, force: true });
  }
});
