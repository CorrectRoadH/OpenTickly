import { client as generatedImportClient } from "./generated/import-api/client.gen.ts";
import type { ImportJob, ImportJobCreateRequest } from "./generated/import-api/types.gen.ts";

import { createImportJob } from "./import/index.ts";
import { unwrapWebApiResult } from "./web-client.ts";

export const importClient = generatedImportClient;

export async function createArchiveImportJobUpload({
  archive,
  organizationName,
}: {
  archive: File;
  organizationName: string;
}): Promise<ImportJob> {
  return submitImportJob({
    archive,
    organization_name: organizationName,
    source: "toggl_export_archive",
  });
}

export async function createTimeEntriesImportJobUpload({
  archive,
  workspaceId,
}: {
  archive: File;
  workspaceId: number;
}): Promise<ImportJob> {
  return submitImportJob({
    archive,
    source: "time_entries_csv",
    workspace_id: workspaceId,
  });
}

async function submitImportJob(body: ImportJobCreateRequest): Promise<ImportJob> {
  return unwrapWebApiResult(createImportJob({ body }));
}
