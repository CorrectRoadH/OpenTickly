import { chromium, expect as expectBrowser } from "@playwright/test";
import { cp, mkdir, mkdtemp, readFile, rm, stat, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterAll, beforeAll, describe, expect, it } from "vite-plus/test";
import { retainPreviousLandingAssets } from "./release-assets.mjs";

const previousDist = process.env.LANDING_PREVIOUS_DIST;
const nextDist = process.env.LANDING_NEXT_DIST;
const origin = "https://landing-cutover.test";
const gettingStarted = "/docs/getting-started";
const aiIntegration = "/docs/ai-integration";

it("carries only the preceding release's own hashed assets into each package", async () => {
  const temp = await mkdtemp(join(tmpdir(), "landing-assets-"));
  try {
    const releases = ["first", "second", "third"].map((name) => join(temp, name));
    const [first, second, third] = releases;
    for (const release of releases) {
      await mkdir(join(release, "dist/assets"), { recursive: true });
      for (const [name, contents] of Object.entries({
        [`${release.split("/").at(-1)}-12345678.js`]: release,
        "shared-12345678.css": "shared",
        "unversioned.js": release,
        "index.html": release,
      })) {
        await writeFile(join(release, "dist/assets", name), contents);
      }
    }

    await retainPreviousLandingAssets({ current: second, previous: first });
    expect(await readFile(join(second, "dist/assets/first-12345678.js"), "utf8")).toBe(first);
    await retainPreviousLandingAssets({ current: third, previous: second });
    expect(await readFile(join(third, "dist/assets/second-12345678.js"), "utf8")).toBe(second);
    expect(await readFile(join(third, "dist/assets/third-12345678.js"), "utf8")).toBe(third);
    expect(await readFile(join(third, "dist/assets/unversioned.js"), "utf8")).toBe(third);
    await expect(stat(join(third, "dist/assets/first-12345678.js"))).rejects.toMatchObject({
      code: "ENOENT",
    });
  } finally {
    await rm(temp, { recursive: true, force: true });
  }
});

describe.runIf(previousDist && nextDist)("published Landing cutover", () => {
  let browser;
  let temp;
  let packagedDist;

  beforeAll(async () => {
    if (await isFile(join(nextDist, "../landing-assets.json"))) {
      packagedDist = nextDist;
    } else {
      temp = await mkdtemp(join(tmpdir(), "landing-cutover-"));
      const previous = join(temp, "previous");
      const current = join(temp, "current");
      packagedDist = join(current, "dist");
      await Promise.all([
        cp(previousDist, join(previous, "dist"), { recursive: true }),
        cp(nextDist, packagedDist, { recursive: true }),
      ]);
      const previousIndex = join(previousDist, "../landing-assets.json");
      if (await isFile(previousIndex)) {
        await cp(previousIndex, join(previous, "landing-assets.json"));
      }
      await retainPreviousLandingAssets({ current, previous });
    }
    browser = await chromium.launch(
      process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH
        ? { executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH }
        : undefined,
    );
  });

  afterAll(async () => {
    await browser?.close();
    if (temp) await rm(temp, { recursive: true, force: true });
  });

  function isFile(path) {
    return stat(path).then(
      (entry) => entry.isFile(),
      () => false,
    );
  }

  async function openFixture({ documentDist, blockEntry = false, dataFailure }, check) {
    const page = await browser.newPage();
    const visits = {
      homepage: 0,
      docs: [],
      dataRequests: 0,
      missingAssets: [],
      sentryEnvelopes: [],
    };
    try {
      await page.route("**/*", async (route) => {
        const url = new URL(route.request().url());
        if (url.hostname.endsWith(".sentry.io")) {
          visits.sentryEnvelopes.push(route.request().postData() ?? "");
          return route.fulfill({ status: 200, body: "{}" });
        }
        if (url.origin !== origin) return route.abort();
        if (url.pathname === "/") {
          visits.homepage += 1;
          return route.fulfill({ path: join(documentDist, "index.html") });
        }
        if (route.request().isNavigationRequest() && url.pathname.startsWith("/docs/")) {
          visits.docs.push(url.pathname);
          return route.fulfill({ path: join(documentDist, url.pathname, "index.html") });
        }
        if (
          url.pathname === `${aiIntegration}.data` &&
          route.request().resourceType() === "fetch"
        ) {
          visits.dataRequests += 1;
          if (
            dataFailure === "persistent" ||
            (dataFailure === "once" && visits.dataRequests === 1)
          ) {
            return route.abort("connectionreset");
          }
          if (dataFailure === "http") {
            return route.fulfill({ status: 503, body: "Unavailable" });
          }
        }
        const file = join(packagedDist, url.pathname);
        const entryUnavailable = blockEntry && url.pathname.startsWith("/assets/entry.client-");
        if (!entryUnavailable && (await isFile(file))) {
          return route.fulfill({ path: file });
        }
        if (url.pathname.startsWith("/assets/")) visits.missingAssets.push(url.pathname);
        return route.fulfill({ status: 404, contentType: "text/html", body: "Not found" });
      });

      await check(page, visits);
    } finally {
      await page.close();
    }
  }

  async function expectHydrated(page, visits) {
    await page.goto(origin);
    await expectBrowser(page.locator("#main-content")).toBeVisible();
    const screenshot = page.getByRole("img", { name: /free and open source time tracking/i });
    await expectBrowser(screenshot).toHaveCount(0);
    await page.getByRole("button", { name: "Show screenshot 2" }).click();
    await expectBrowser(screenshot).toBeVisible();
    expect(visits.missingAssets).toEqual([]);
    expect(visits.homepage).toBe(1);
  }

  it("hydrates the old homepage using the assets available after cutover", async () => {
    await openFixture({ documentDist: previousDist }, expectHydrated);
  }, 15_000);

  it("still hydrates the current homepage", async () => {
    await openFixture({ documentDist: packagedDist }, expectHydrated);
  }, 15_000);

  it("leaves the old homepage visible without reloading or reporting to Sentry if entry.client is missing", async () => {
    await openFixture({ documentDist: previousDist, blockEntry: true }, async (page, visits) => {
      const missingAsset = page.waitForResponse(
        (response) => response.url().includes("/assets/entry.client-") && response.status() === 404,
      );
      const entryFailure = page.waitForEvent("pageerror");
      await page.goto(origin);
      await Promise.all([missingAsset, entryFailure]);
      await expectBrowser(page.getByRole("heading", { level: 1 })).toBeVisible();
      expect(visits.homepage).toBe(1);
      expect(visits.sentryEnvelopes).toEqual([]);
    });
  }, 15_000);

  async function navigateToAIIntegration(page) {
    await page.goto(`${origin}${gettingStarted}`);
    await expectBrowser(page.getByRole("main").getByRole("heading", { level: 1 })).toHaveText(
      "Getting Started with OpenTickly",
    );
    await page.getByRole("link", { name: "AI Integration", exact: true }).first().click();
  }

  it("retries a transient docs data request and finishes navigation in the same document", async () => {
    await openFixture({ documentDist: packagedDist, dataFailure: "once" }, async (page, visits) => {
      await navigateToAIIntegration(page);
      await expectBrowser(page).toHaveURL(`${origin}${aiIntegration}`);
      await expectBrowser(page.getByRole("main").getByRole("heading", { level: 1 })).toHaveText(
        "AI Integration",
      );
      expect(visits.dataRequests).toBe(2);
      expect(visits.docs).toEqual([gettingStarted]);
    });
  }, 15_000);

  it("shows the existing error and reports to Sentry when both docs data requests fail", async () => {
    await openFixture(
      { documentDist: packagedDist, dataFailure: "persistent" },
      async (page, visits) => {
        await navigateToAIIntegration(page);
        await expectBrowser(page.getByRole("heading", { level: 1 })).toHaveText("Request failed");
        await expect
          .poll(() => visits.sentryEnvelopes.some((body) => body.includes('"type":"event"')))
          .toBe(true);
        expect(visits.dataRequests).toBe(2);
        expect(visits.docs).toEqual([gettingStarted]);
      },
    );
  }, 15_000);

  it("keeps HTTP errors on the existing error path without retrying", async () => {
    await openFixture({ documentDist: packagedDist, dataFailure: "http" }, async (page, visits) => {
      await navigateToAIIntegration(page);
      await expectBrowser(page).toHaveURL(`${origin}${aiIntegration}`);
      await expectBrowser(page.getByRole("heading", { level: 1 })).toHaveText("Error");
      expect(visits.dataRequests).toBe(1);
      expect(visits.docs).toEqual([gettingStarted]);
    });
  }, 15_000);
});
