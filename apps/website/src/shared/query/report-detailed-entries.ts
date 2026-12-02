import { useQuery } from "@tanstack/react-query";
import { z } from "zod";
import { postReportsApiV3WorkspaceByWorkspaceIdSearchTimeEntries } from "../api/public/reports/index.ts";
import { unwrapWebApiResult } from "../api/web-client.ts";
import type { WeeklyReportQueryOptions } from "./web-shell.ts";

// The upstream schema declares this response as a string. Validate the actual
// detailed-report wire shape at the adapter boundary; dur is milliseconds.
const detailedEntrySchema = z.object({
  billable: z.boolean(),
  client_name: z.string().optional(),
  description: z.string(),
  dur: z.number(),
  id: z.number(),
  project_id: z.number().optional(),
  project_name: z.string().optional(),
  start: z.string(),
  stop: z.string().optional(),
  tag_names: z.array(z.string()).optional(),
  user_id: z.number(),
  username: z.string().optional(),
});
const detailedEntriesSchema = z.array(detailedEntrySchema);

export type ReportDetailedEntry = {
  billable: boolean;
  clientName: string;
  description: string;
  durationSeconds: number;
  id: number;
  projectId: number | null;
  projectName: string;
  start: string;
  stop: string | undefined;
  tagNames: string[];
  userName: string;
};

/**
 * Workspace-wide detailed report rows (every member the viewer may see), from
 * POST /reports/api/v3/workspace/{id}/search/time_entries. Durations already
 * have the report's rounding applied.
 */
export function useReportDetailedEntries(
  workspaceId: number,
  options: WeeklyReportQueryOptions,
  enabled = true,
) {
  return useQuery({
    enabled,
    queryKey: ["report-detailed-entries", workspaceId, options],
    queryFn: async (): Promise<ReportDetailedEntry[]> => {
      const payload = await unwrapWebApiResult(
        postReportsApiV3WorkspaceByWorkspaceIdSearchTimeEntries({
          path: { workspace_id: workspaceId },
          body: {
            start_date: options.startDate,
            end_date: options.endDate,
            rounding: options.rounding,
            rounding_minutes: options.roundingMinutes,
            description: options.description,
            project_ids: options.projectIds,
            tag_ids: options.tagIds,
          },
        }),
      );
      return detailedEntriesSchema
        .parse(typeof payload === "string" ? JSON.parse(payload) : payload)
        .map((entry) => ({
          billable: entry.billable,
          clientName: entry.client_name ?? "",
          description: entry.description,
          durationSeconds: entry.dur / 1000,
          id: entry.id,
          projectId: entry.project_id ?? null,
          projectName: entry.project_name ?? "",
          start: entry.start,
          stop: entry.stop,
          tagNames: entry.tag_names ?? [],
          userName: entry.username ?? "",
        }));
    },
  });
}
