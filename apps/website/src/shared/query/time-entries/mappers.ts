import type { GithubComTogglTogglApiInternalModelsTimeEntry as TimeEntry } from "../../api/generated/public-track/types.gen.ts";
import type { TimeEntrySearchItem } from "../../api/generated/web/types.gen.ts";
export function searchItemToTrackTimeEntry(item: TimeEntrySearchItem): TimeEntry {
  return {
    id: item.id,
    workspace_id: item.workspace_id,
    wid: item.workspace_id,
    description: item.description,
    project_id: item.project_id,
    project_name: item.project_name ?? undefined,
    project_color: item.project_color ?? undefined,
    tag_ids: item.tag_ids,
    tags: item.tags,
    billable: item.billable,
    start: item.start,
    stop: item.stop ?? undefined,
    duration: item.duration,
    task_id: item.task_id,
    task_name: item.task_name ?? undefined,
  };
}
