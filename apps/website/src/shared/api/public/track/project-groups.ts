import { client } from "../../transport/public-track.ts";
import type { GetProjectGroupsResponses } from "../../generated/public-track/types.gen.ts";

// Upstream declares project_ids as GET formData, which the generator omits.
// Keep that spec read-only and send the filter expected by the public handler.
export function getProjectGroups({
  workspaceId,
  projectIds,
}: {
  workspaceId: number;
  projectIds: number[];
}) {
  return client<GetProjectGroupsResponses>({
    method: "GET",
    url: "/workspaces/{workspace_id}/project_groups",
    path: { workspace_id: workspaceId },
    query: { project_ids: projectIds.join(",") },
  });
}
