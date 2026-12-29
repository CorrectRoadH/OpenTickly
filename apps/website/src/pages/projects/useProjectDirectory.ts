import { useTranslation } from "react-i18next";
import {
  useClientsQuery,
  useGroupsQuery,
  useProjectGroupsQuery,
  useProjectsQuery,
  useWorkspaceUsersQuery,
} from "../../shared/query/web-shell.ts";
import { useQuery } from "@tanstack/react-query";
import { getWorkspaceProjectUsers } from "../../shared/api/public/track/index.ts";
import { unwrapWebApiResult } from "../../shared/api/web-client.ts";
import { categorizeProject } from "./projects-page-helpers.ts";
import type { ProjectFilterState } from "./useProjectFilters.ts";

export function useProjectDirectory(workspaceId: number, filters: ProjectFilterState) {
  const { t } = useTranslation("projects");
  const {
    filterClientIds,
    filterMemberIds,
    filterBillable,
    filterName,
    filterTemplate,
    selectedStatuses,
  } = filters;
  const projectsQuery = useProjectsQuery(
    workspaceId,
    selectedStatuses.has("archived") ? "all" : "active",
  );
  const workspaceUsersQuery = useWorkspaceUsersQuery(workspaceId);
  const groupsQuery = useGroupsQuery(workspaceId);
  const projectGroupsQuery = useProjectGroupsQuery(
    workspaceId,
    (projectsQuery.data ?? []).flatMap((project) => (project.id == null ? [] : [project.id])),
  );
  const clientsQuery = useClientsQuery(workspaceId);
  // Fetch all project-user mappings for member filtering
  const projectUsersQuery = useQuery({
    queryKey: ["project-users-all", workspaceId],
    queryFn: () =>
      unwrapWebApiResult(
        getWorkspaceProjectUsers({
          path: { workspace_id: workspaceId },
        }),
      ),
  });
  const projectUsersByProject = (() => {
    const map = new Map<number, Set<number>>();
    for (const pu of projectUsersQuery.data ?? []) {
      const pid = pu.project_id;
      const uid = pu.user_id;
      if (pid == null || uid == null) continue;
      const set = map.get(pid) ?? new Set();
      set.add(uid);
      map.set(pid, set);
    }
    return map;
  })();

  const workspaceGroups = (groupsQuery.data ?? []).filter(
    (g): g is { id: number; name: string } & typeof g => g.id != null && g.name != null,
  );
  const projectGroupsByProject = (() => {
    const map = new Map<number, { projectGroupId: number; groupId: number }>();
    for (const pg of projectGroupsQuery.data ?? []) {
      if (pg.pid != null && pg.group_id != null && pg.id != null) {
        map.set(pg.pid, { projectGroupId: pg.id, groupId: pg.group_id });
      }
    }
    return map;
  })();
  const teamOptions = [
    { label: t("everyone"), value: "everyone" },
    { label: t("private"), value: "private" },
    ...workspaceGroups.map((g) => ({ label: g.name, value: `group:${g.id}` })),
  ];

  const clientsList = (clientsQuery.data ?? [])
    .filter((c): c is { id: number; name: string } => c.id != null && c.name != null)
    .map((c) => ({ id: c.id, name: c.name }));
  const projects = (() => {
    const all = projectsQuery.data ?? [];
    return all.filter((p) => {
      if (!selectedStatuses.has(categorizeProject(p))) return false;
      if (filterClientIds.size > 0 && !filterClientIds.has(p.client_id ?? 0)) return false;
      if (filterMemberIds.size > 0 && p.id != null) {
        const projectMembers = projectUsersByProject.get(p.id);
        if (!projectMembers || ![...filterMemberIds].some((mid) => projectMembers.has(mid)))
          return false;
      }
      if (filterBillable === "billable" && !p.billable) return false;
      if (filterBillable === "non-billable" && p.billable) return false;
      if (filterTemplate === "template" && !p.template) return false;
      if (filterTemplate === "non-template" && p.template) return false;
      if (filterName.trim()) {
        const q = filterName.trim().toLowerCase();
        if (!(p.name ?? "").toLowerCase().includes(q)) return false;
      }
      return true;
    });
  })();
  const workspaceMembers = (workspaceUsersQuery.data ?? [])
    .filter((member) => member.id != null && member.inactive !== true)
    .map((member) => ({
      email: member.email ?? undefined,
      id: member.id as number,
      name: member.fullname?.trim() || member.email?.trim() || `User ${member.id}`,
    }));
  return {
    projectsQuery,
    projectGroupsQuery,
    workspaceGroups,
    projectGroupsByProject,
    teamOptions,
    clientsList,
    projects,
    workspaceMembers,
  };
}
