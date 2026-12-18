import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import {
  getWorkspace,
  postWorkspaceIcalReset,
  postWorkspaceIcalToggle,
} from "../api/public/track/index.ts";
import { unwrapWebApiResult } from "../api/web-client.ts";

export type WorkspaceICalFeed = {
  enabled: boolean;
  url: string;
};

function workspaceICalFeedQueryKey(workspaceId: number) {
  return ["workspace-ical-feed", workspaceId] as const;
}

/**
 * The API returns `ical_url` absolute when the instance site URL is configured
 * and root-relative otherwise; calendar apps need an absolute URL.
 */
function resolveICalFeedUrl(icalUrl: string | undefined): string {
  if (!icalUrl) return "";
  return new URL(icalUrl, window.location.origin).toString();
}

export function useWorkspaceICalFeedQuery(workspaceId: number) {
  return useQuery({
    queryFn: async () => unwrapWebApiResult(getWorkspace({ path: { workspace_id: workspaceId } })),
    queryKey: workspaceICalFeedQueryKey(workspaceId),
    select: (workspace): WorkspaceICalFeed => {
      const url = resolveICalFeedUrl(workspace.ical_url);
      return { enabled: Boolean(workspace.ical_enabled) && url !== "", url };
    },
  });
}

export function useToggleICalFeedMutation(workspaceId: number) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () =>
      unwrapWebApiResult(postWorkspaceIcalToggle({ path: { workspace_id: workspaceId } })),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: workspaceICalFeedQueryKey(workspaceId) });
    },
  });
}

export function useResetICalFeedMutation(workspaceId: number) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () =>
      unwrapWebApiResult(postWorkspaceIcalReset({ path: { workspace_id: workspaceId } })),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: workspaceICalFeedQueryKey(workspaceId) });
    },
  });
}
