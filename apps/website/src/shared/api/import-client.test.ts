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
    vi.stubGlobal(
      "fetch",
      vi.fn(() => Promise.reject(new TypeError("Failed to fetch"))),
    );

    const failure = upload();

    await expect(failure).rejects.toBeInstanceOf(WebApiError);
    await expect(failure).rejects.toMatchObject({ status: 0 });
  });

  it("keeps the HTTP status and error body of a rejected upload", async () => {
    const body = { code: "import_invalid_archive", message: "Archive is not a CSV" };
    vi.stubGlobal(
      "fetch",
      vi.fn(() =>
        Promise.resolve(
          new Response(JSON.stringify(body), {
            status: 422,
            headers: { "Content-Type": "application/json" },
          }),
        ),
      ),
    );

    const failure = upload();

    await expect(failure).rejects.toBeInstanceOf(WebApiError);
    await expect(failure).rejects.toMatchObject({ status: 422, data: body });
  });
});
