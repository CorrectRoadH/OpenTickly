import { describe, expect, it, vi } from "vite-plus/test";

import { fetchAllPages } from "./fetch-all-pages.ts";

function pagedSource(total: number) {
  const all = Array.from({ length: total }, (_, index) => index);
  return vi.fn(async (page: number, perPage: number) =>
    all.slice((page - 1) * perPage, page * perPage),
  );
}

describe("fetchAllPages", () => {
  it("keeps fetching until a page comes back short", async () => {
    const source = pagedSource(173);
    const items = await fetchAllPages(source, 151);
    expect(items).toHaveLength(173);
    expect(items.at(-1)).toBe(172);
    expect(source).toHaveBeenCalledTimes(2);
  });

  it("asks once more when the last page is exactly full", async () => {
    const source = pagedSource(400);
    expect(await fetchAllPages(source, 200)).toHaveLength(400);
    expect(source).toHaveBeenCalledTimes(3);
  });

  it("treats an empty response as the end", async () => {
    expect(await fetchAllPages(async () => undefined)).toEqual([]);
  });
});
