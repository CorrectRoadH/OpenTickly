/** @vitest-environment node */
// Use the native Fetch stack so multipart uploads share one File and FormData implementation.
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { createTimeEntriesImportJobUpload } from "./import-client.ts";
import { WebApiError } from "./web-client.ts";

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
