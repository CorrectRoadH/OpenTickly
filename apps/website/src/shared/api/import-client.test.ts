/** @vitest-environment node */
// Use the native Fetch stack so multipart uploads share one File and FormData implementation.
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { createTimeEntriesImportJobUpload } from "./import-client.ts";
import { WebApiError } from "./web-client.ts";
import { getImportJob } from "./import/index.ts";

function upload() {
  return createTimeEntriesImportJobUpload({
    archive: new File(["a,b\n"], "entries.csv", { type: "text/csv" }),
    workspaceId: 42,
  });
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("import client error handling", () => {
  it("reports a network failure as a WebApiError instead of crashing on a missing response", async () => {
    const fetch = vi.fn(() => Promise.reject(new TypeError("Failed to fetch")));
    vi.stubGlobal("fetch", fetch);

    const failure = upload();

    await expect(failure).rejects.toBeInstanceOf(WebApiError);
    await expect(failure).rejects.toMatchObject({ status: 0 });
    expect(fetch).toHaveBeenCalledOnce();
  });

  it("keeps the HTTP status and error body of a rejected upload", async () => {
    const body = { code: "import_invalid_archive", message: "Archive is not a CSV" };
    const fetch = vi.fn<(request: Request) => Promise<Response>>(() =>
      Promise.resolve(
        new Response(JSON.stringify(body), {
          status: 422,
          headers: { "Content-Type": "application/json" },
        }),
      ),
    );
    vi.stubGlobal("fetch", fetch);

    const failure = upload();

    await expect(failure).rejects.toBeInstanceOf(WebApiError);
    await expect(failure).rejects.toMatchObject({ status: 422, data: body });
    const form = await fetch.mock.calls[0][0].formData();
    const file = form.get("archive");
    if (!(file instanceof File)) throw new Error("Expected a multipart archive file");
    expect(file.name).toBe("entries.csv");
    expect(await file.text()).toBe("a,b\n");
  });
});

it("sends the CSV fields and retrieves the accepted job by its encoded ID", async () => {
  const job = { job_id: "a/b ?", workspace_id: 42, status: "queued" };
  const fetch = vi
    .fn<(request: Request) => Promise<Response>>()
    .mockResolvedValueOnce(Response.json(job, { status: 202 }))
    .mockResolvedValueOnce(Response.json(job));
  vi.stubGlobal("fetch", fetch);

  await expect(upload()).resolves.toEqual(job);
  const request = fetch.mock.calls[0][0];
  expect(request.url).toBe("http://localhost/import/v1/jobs");
  expect(request.credentials).toBe("same-origin");
  const form = await request.formData();
  expect(form.get("workspace_id")).toBe("42");
  expect(form.get("source")).toBe("time_entries_csv");
  const result = await getImportJob({ path: { job_id: job.job_id } });
  expect(result.data).toEqual(job);
  expect(fetch.mock.calls[1][0].url).toBe("http://localhost/import/v1/jobs/a%2Fb%20%3F");
});
