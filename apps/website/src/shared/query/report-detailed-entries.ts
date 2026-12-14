import { useReportScope } from "./useReportScope.ts";
import { useQuery } from "@tanstack/react-query";
import { z } from "zod";
import { postReportsApiV3WorkspaceByWorkspaceIdSearchTimeEntries } from "../api/public/reports/index.ts";
import { unwrapWebApiResult } from "../api/web-client.ts";
import type { WeeklyReportQueryOptions } from "./web-shell.ts";

// The upstream schema declares this response as a string. Validate the actual
// detailed-report wire shape at the adapter boundary; dur is milliseconds.
const detailedRowsSchema = z.array(
  z.object({
    billable: z.boolean(),
    client_name: z.string().optional(),
    description: z.string(),
    dur: z.number(),
    id: z.number(),
    project_color: z.string().optional(),
    project_name: z.string().optional(),
    start: z.string(),
    stop: z.string().optional(),
    tag_names: z.array(z.string()).optional(),
    user_id: z.number(),
    username: z.string(),
  }),
);

export type ReportDetailedEntry = {
  billable: boolean;
  clientName: string;
  description: string;
  id: number;
  projectColor?: string;
  projectName: string;
  seconds: number;
  start: string;
  stop?: string;
  tagNames: string[];
  userId: number;
  userName: string;
};

/** Workspace-wide Detailed report rows: every entry the Summary report totals. */
export function useReportDetailedEntries(
  workspaceId: number,
  options: WeeklyReportQueryOptions,
  { enabled }: { enabled: boolean },
) {
  const scope = useReportScope();
  return useQuery({
    enabled: enabled && scope.enabled,
    queryKey: ["report-detailed-entries", workspaceId, options, scope.key],
    queryFn: async (): Promise<ReportDetailedEntry[]> => {
      const payload = await unwrapWebApiResult(
        postReportsApiV3WorkspaceByWorkspaceIdSearchTimeEntries({
          path: { workspace_id: workspaceId },
          body: {
            user_ids: scope.userIds,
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
      return detailedRowsSchema
        .parse(typeof payload === "string" ? JSON.parse(payload) : payload)
        .map((row) => ({
          billable: row.billable,
          clientName: row.client_name ?? "",
          description: row.description,
          id: row.id,
          projectColor: row.project_color,
          projectName: row.project_name ?? "",
          seconds: row.dur / 1000,
          start: row.start,
          stop: row.stop,
          tagNames: row.tag_names ?? [],
          userId: row.user_id,
          userName: row.username,
        }));
    },
  });
}
