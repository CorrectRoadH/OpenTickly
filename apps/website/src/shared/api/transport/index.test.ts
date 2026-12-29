/** @vitest-environment node */
import { expect, it } from "vite-plus/test";
import { getEventFilters } from "../public/webhooks/index.ts";
import { client } from "./public-track.ts";

it("serializes Track path lists, query styles and JSON with same-origin credentials", async () => {
  const result = await client({
    method: "PATCH",
    url: "/workspaces/{workspace}/time_entries/{ids}",
    path: { workspace: 42, ids: [1, 2] },
    query: { project_ids: [3, 4], tag: ["a b", "c"], since: undefined },
    styles: { query: { project_ids: { style: "form", explode: false } } },
    body: { description: "edit" },
    fetch: async () => new Response(null, { status: 204 }),
  });
  const { request } = result;
  if (!request) throw new Error("Missing request");
  const url = new URL(request.url);
  expect(url.pathname).toBe("/api/v9/workspaces/42/time_entries/1,2");
  expect([...url.searchParams]).toEqual([
    ["project_ids", "3,4"],
    ["tag", "a b"],
    ["tag", "c"],
  ]);
  expect(request.credentials).toBe("same-origin");
  expect(request.headers.get("content-type")).toBe("application/json");
  expect(await request.json()).toEqual({ description: "edit" });
  expect(result.data).toEqual({});
});

it("keeps Webhooks failures inspectable and honors throwOnError", async () => {
  const fetch = async () => new Response("offline", { status: 503 });
  const result = await getEventFilters({ fetch });
  expect(result.request?.url).toBe("http://localhost/webhooks/api/v1/event_filters");
  expect(result.response?.status).toBe(503);
  expect(result.error).toBe("offline");
  await expect(getEventFilters({ fetch, throwOnError: true })).rejects.toBe("offline");
});

it("returns download bytes and forwards cancellation to fetch", async () => {
  const controller = new AbortController();
  const result = await client<{ "200": Blob }>({
    method: "GET",
    url: "/download",
    parseAs: "blob",
    signal: controller.signal,
    fetch: async () => new Response(new Uint8Array([0, 255])),
  });
  expect(await result.data?.bytes()).toEqual(new Uint8Array([0, 255]));
  controller.abort();
  expect(result.request?.signal.aborted).toBe(true);
});
