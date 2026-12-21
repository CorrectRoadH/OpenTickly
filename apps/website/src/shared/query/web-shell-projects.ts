import { traceOperation } from "@opentickly/monitoring/operations";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import type {
  GithubComTogglTogglApiInternalModelsProject,
  ModelsProjectStatistics,
  ModelsSimpleWorkspaceUser,
} from "../api/generated/public-track/types.gen.ts";
import { unwrapWebApiResult } from "../api/web-client.ts";
import { fetchAllPages } from "./fetch-all-pages.ts";
import {
  deleteWorkspaceProject,
  getProjects,
  getWorkspaceProjectUsers,
  getWorkspaceUsers,
  getWorkspacesByWorkspaceIdProjectsByProjectId,
  getWorkspacesByWorkspaceIdProjectsByProjectIdStatistics,
  postPinnedProject,
  postWorkspaceProjectCreate,
  postWorkspaceProjectUsers,
  putWorkspaceProject,
  putWorkspaceProjectUsers,
} from "../api/public/track/index.ts";

import {
  type CreateProjectRequest,
  type ProjectListStatusFilter,
  type UpdateProjectRequest,
} from "./web-shell.ts";

const projectsQueryKey = (workspaceId: number, status: ProjectListStatusFilter) =>
  ["projects", workspaceId, status] as const;

export function useProjectsQuery(workspaceId: number, status: ProjectListStatusFilter = "all") {
  return useQuery({
    queryFn: () =>
      traceOperation("project.list", () =>
        fetchAllPages((page, perPage) =>
          unwrapWebApiResult(
            getProjects({
              path: {
                workspace_id: workspaceId,
              },
              query: {
                active: status === "all" ? undefined : status === "active",
                name: "",
                only_templates: false,
                page,
                per_page: perPage,
                search: "",
                sort_field: "name",
                sort_order: "ASC",
                sort_pinned: true,
              },
            }),
          ),
        ),
      ),
    queryKey: projectsQueryKey(workspaceId, status),
    staleTime: 60 * 1000,
  });
}

export function useProjectDetailQuery(workspaceId: number, projectId: number) {
  return useQuery({
    queryFn: () =>
      traceOperation(
        "project.list",
        () =>
          unwrapWebApiResult(
            getWorkspacesByWorkspaceIdProjectsByProjectId({
              path: {
                project_id: projectId,
                workspace_id: workspaceId,
              },
            }),
          ) as Promise<GithubComTogglTogglApiInternalModelsProject>,
      ),
    queryKey: ["project-detail", workspaceId, projectId],
  });
}

export function useProjectStatisticsQuery(workspaceId: number, projectId: number) {
  return useQuery({
    queryFn: () =>
      unwrapWebApiResult(
        getWorkspacesByWorkspaceIdProjectsByProjectIdStatistics({
          path: {
            project_id: projectId,
            workspace_id: workspaceId,
          },
        }),
      ) as Promise<ModelsProjectStatistics>,
    queryKey: ["project-statistics", workspaceId, projectId],
  });
}

export function useCreateProjectMutation(workspaceId: number) {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (request: CreateProjectRequest) =>
      traceOperation("project.save", () =>
        unwrapWebApiResult(
          postWorkspaceProjectCreate({
            body: {
              billable: request.billable,
              client_id: request.clientId,
              color: request.color,
              currency: request.currency,
              end_date: request.endDate,
              estimated_hours: request.estimatedHours,
              fixed_fee: request.fixedFee,
              is_private: request.isPrivate,
              name: request.name,
              rate: request.rate,
              recurring: request.recurring,
              start_date: request.startDate,
              template: request.template,
            },
            path: {
              workspace_id: workspaceId,
            },
          }),
        ),
      ),
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: ["projects", workspaceId],
      });
    },
  });
}

export function useUpdateProjectMutation(workspaceId: number) {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (request: UpdateProjectRequest) =>
      traceOperation("project.save", () =>
        unwrapWebApiResult(
          putWorkspaceProject({
            body: {
              active: request.active,
              billable: request.billable,
              client_id: request.clientId,
              color: request.color,
              currency: request.currency,
              end_date: request.endDate,
              estimated_hours: request.estimatedHours,
              fixed_fee: request.fixedFee,
              is_private: request.isPrivate,
              name: request.name,
              rate: request.rate,
              recurring: request.recurring,
              start_date: request.startDate,
              template: request.template,
            },
            path: {
              project_id: request.projectId,
              workspace_id: workspaceId,
            },
          }),
        ),
      ),
    onSuccess: async (_, variables) => {
      await Promise.all([
        queryClient.invalidateQueries({
          queryKey: ["projects", workspaceId],
        }),
        queryClient.invalidateQueries({
          queryKey: ["project-detail", workspaceId, variables.projectId],
        }),
      ]);
    },
  });
}

export function useArchiveProjectMutation(workspaceId: number) {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (projectId: number) =>
      unwrapWebApiResult(
        putWorkspaceProject({
          body: {
            active: false,
          },
          path: {
            project_id: projectId,
            workspace_id: workspaceId,
          },
        }),
      ),
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: ["projects", workspaceId],
      });
    },
  });
}

export function useRestoreProjectMutation(workspaceId: number) {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (projectId: number) =>
      unwrapWebApiResult(
        putWorkspaceProject({
          body: {
            active: true,
          },
          path: {
            project_id: projectId,
            workspace_id: workspaceId,
          },
        }),
      ),
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: ["projects", workspaceId],
      });
    },
  });
}

export function usePinProjectMutation(workspaceId: number) {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (projectId: number) =>
      unwrapWebApiResult(
        postPinnedProject({
          body: {
            pin: true,
          },
          path: {
            project_id: projectId,
            workspace_id: workspaceId,
          },
        }),
      ),
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: ["projects", workspaceId],
      });
    },
  });
}

export function useUnpinProjectMutation(workspaceId: number) {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (projectId: number) =>
      unwrapWebApiResult(
        postPinnedProject({
          body: {
            pin: false,
          },
          path: {
            project_id: projectId,
            workspace_id: workspaceId,
          },
        }),
      ),
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: ["projects", workspaceId],
      });
    },
  });
}

export function useProjectMembersQuery(workspaceId: number, projectId: number) {
  return useQuery({
    enabled: projectId > 0,
    queryFn: () =>
      unwrapWebApiResult(
        getWorkspaceProjectUsers({
          path: {
            workspace_id: workspaceId,
          },
          query: {
            project_ids: String(projectId),
          },
        }),
      ),
    queryKey: ["project-members", workspaceId, projectId],
  });
}

export function useWorkspaceUsersQuery(workspaceId: number) {
  return useQuery<Array<ModelsSimpleWorkspaceUser>>({
    queryFn: () =>
      unwrapWebApiResult(
        getWorkspaceUsers({
          path: {
            workspace_id: workspaceId,
          },
        }),
      ),
    queryKey: ["workspace-users", workspaceId],
  });
}

export function useAddProjectMemberMutation(workspaceId: number) {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({
      isManager = false,
      laborCost,
      laborCostChangeMode,
      projectId,
      rate,
      rateChangeMode,
      userId,
    }: {
      isManager?: boolean;
      laborCost?: number;
      laborCostChangeMode?: "override-all" | "override-current" | "start-today";
      projectId: number;
      rate?: number;
      rateChangeMode?: "override-all" | "override-current" | "start-today";
      userId: number;
    }) =>
      unwrapWebApiResult(
        postWorkspaceProjectUsers({
          body: {
            manager: isManager,
            project_id: projectId,
            user_id: userId,
            ...(rate !== undefined ? { rate } : {}),
            ...(rateChangeMode !== undefined ? { rate_change_mode: rateChangeMode } : {}),
            ...(laborCost !== undefined ? { labor_cost: laborCost } : {}),
            ...(laborCostChangeMode !== undefined
              ? { labor_cost_change_mode: laborCostChangeMode }
              : {}),
          },
          path: {
            workspace_id: workspaceId,
          },
        }),
      ),
    onSuccess: async (_, variables) => {
      await queryClient.invalidateQueries({
        queryKey: ["project-members", workspaceId, variables.projectId],
      });
      await queryClient.invalidateQueries({
        queryKey: ["project-users-all", workspaceId],
      });
      await queryClient.invalidateQueries({
        queryKey: ["projects", workspaceId],
      });
    },
  });
}

export type ProjectUserRateChangeMode = "override-all" | "override-current" | "start-today";

export type UpdateProjectMemberVariables = {
  laborCost?: number;
  laborCostChangeMode?: ProjectUserRateChangeMode;
  manager?: boolean;
  projectId: number;
  projectUserId: number;
  rate?: number;
  rateChangeMode?: ProjectUserRateChangeMode;
};

export function useUpdateProjectMemberMutation(workspaceId: number) {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({
      laborCost,
      laborCostChangeMode,
      manager,
      projectUserId,
      rate,
      rateChangeMode,
    }: UpdateProjectMemberVariables) =>
      unwrapWebApiResult(
        putWorkspaceProjectUsers({
          body: {
            ...(manager !== undefined ? { manager } : {}),
            ...(rate !== undefined ? { rate } : {}),
            ...(rateChangeMode !== undefined ? { rate_change_mode: rateChangeMode } : {}),
            ...(laborCost !== undefined ? { labor_cost: laborCost } : {}),
            ...(laborCostChangeMode !== undefined
              ? { labor_cost_change_mode: laborCostChangeMode }
              : {}),
          },
          path: {
            project_user_id: projectUserId,
            workspace_id: workspaceId,
          },
        }),
      ),
    onSuccess: async (_, variables) => {
      await queryClient.invalidateQueries({
        queryKey: ["project-members", workspaceId, variables.projectId],
      });
      await queryClient.invalidateQueries({
        queryKey: ["project-users-all", workspaceId],
      });
    },
  });
}

export function useDeleteProjectMutation(workspaceId: number) {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({
      projectId,
      teDeletionMode = "unassign",
      reassignTo,
    }: {
      projectId: number;
      reassignTo?: number;
      teDeletionMode?: "delete" | "unassign";
    }) =>
      unwrapWebApiResult(
        deleteWorkspaceProject({
          path: {
            project_id: projectId,
            workspace_id: workspaceId,
          },
          query: {
            teDeletionMode,
            ...(reassignTo != null ? { reassign_to: String(reassignTo) } : {}),
          } as Record<string, string>,
        }),
      ),
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: ["projects", workspaceId],
      });
    },
  });
}
