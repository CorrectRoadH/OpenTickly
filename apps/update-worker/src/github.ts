/**
 * Fetches the releases list for a GitHub repo. Cloudflare caches successful
 * responses for 5 minutes. GitHub HTTP errors are not cached.
 */

export interface GithubRelease {
  tag_name: string;
  name: string | null;
  html_url: string;
  published_at: string | null;
  body: string | null;
  draft: boolean;
  prerelease: boolean;
}

const CACHE_TTL_SECONDS = 300;
const RELEASES_PER_PAGE = 30;

export async function fetchReleases(repo: string, token?: string): Promise<GithubRelease[]> {
  if (!/^[A-Za-z0-9_.-]+\/[A-Za-z0-9_.-]+$/.test(repo)) {
    throw new Error(`github: invalid repo "${repo}"`);
  }
  const url = `https://api.github.com/repos/${repo}/releases?per_page=${RELEASES_PER_PAGE}`;
  const headers: Record<string, string> = {
    "User-Agent": "opentoggl-update-worker",
    Accept: "application/vnd.github+json",
    "X-GitHub-Api-Version": "2022-11-28",
  };
  if (token) headers.Authorization = `Bearer ${token}`;

  const resp = await fetch(url, {
    headers,
    cf: {
      cacheEverything: true,
      cacheTtlByStatus: { "200-299": CACHE_TTL_SECONDS, "400-599": -1 },
    },
  });
  if (!resp.ok) {
    throw new Error(`github: ${resp.status} ${resp.statusText}`);
  }
  const body = (await resp.json()) as unknown;
  if (!Array.isArray(body)) {
    throw new Error("github: releases response is not an array");
  }
  return body as GithubRelease[];
}
