/*
 * Fetch every page of a paged list endpoint. The Toggl-compatible project
 * list returns at most 200 items per page (151 by default), so a single
 * request silently drops the rest of a large workspace.
 */
export const MAX_PER_PAGE = 200;
const MAX_PAGES = 100;

export async function fetchAllPages<T>(
  fetchPage: (page: number, perPage: number) => Promise<T[] | undefined>,
  perPage: number = MAX_PER_PAGE,
): Promise<T[]> {
  const items: T[] = [];
  for (let page = 1; page <= MAX_PAGES; page += 1) {
    const batch = (await fetchPage(page, perPage)) ?? [];
    items.push(...batch);
    if (batch.length < perPage) return items;
  }
  throw new Error(`List has more than ${MAX_PAGES * perPage} items`);
}
