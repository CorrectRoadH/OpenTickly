import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import {
  disableInstanceUserApi,
  fetchInstanceConfig,
  fetchInstanceUsers,
  fetchInstanceVersion,
  fetchOrganizations,
  type InstanceVersion,
  restoreInstanceUserApi,
  sendTestEmailApi,
  updateInstanceConfigApi,
  fetchInstanceOidcConfig,
  testInstanceOidcConfigApi,
  updateInstanceOidcConfigApi,
} from "../api/admin-client.ts";
import type { InstanceOidcConfig, UpdateInstanceOidcConfigRequest } from "../api/admin-client.ts";
import type {
  InstanceConfig,
  UpdateInstanceConfigRequest,
  InstanceUserList,
  OrganizationList,
} from "../api/generated/admin/types.gen.ts";

export { useInstanceHealthQuery } from "./instance-health.ts";

export function useInstanceUsersQuery(params?: {
  status?: "active" | "disabled" | "all";
  query?: string;
  page?: number;
}) {
  return useQuery<InstanceUserList>({
    queryKey: ["instance-admin", "users", params],
    queryFn: () =>
      fetchInstanceUsers({
        status: params?.status,
        query: params?.query,
        page: params?.page,
      }),
    retry: false,
  });
}

export function useDisableInstanceUserMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (userId: number) => disableInstanceUserApi(userId),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["instance-admin", "users"] });
    },
  });
}

export function useRestoreInstanceUserMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (userId: number) => restoreInstanceUserApi(userId),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["instance-admin", "users"] });
    },
  });
}

export function useInstanceConfigQuery() {
  return useQuery<InstanceConfig>({
    queryKey: ["instance-admin", "config"],
    queryFn: fetchInstanceConfig,
    retry: false,
  });
}

export function useUpdateInstanceConfigMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (body: UpdateInstanceConfigRequest) => updateInstanceConfigApi(body),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["instance-admin", "config"] });
    },
  });
}

export const instanceOidcConfigQueryKey = ["instance-admin", "sso", "oidc"] as const;

export function useInstanceOidcConfigQuery() {
  return useQuery<InstanceOidcConfig>({
    queryKey: instanceOidcConfigQueryKey,
    queryFn: fetchInstanceOidcConfig,
    retry: false,
  });
}

export function useUpdateInstanceOidcConfigMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (body: UpdateInstanceOidcConfigRequest) => updateInstanceOidcConfigApi(body),
    onSuccess: (saved) => {
      queryClient.setQueryData(instanceOidcConfigQueryKey, saved);
    },
    onError: () => {
      void queryClient.invalidateQueries({ queryKey: instanceOidcConfigQueryKey });
    },
  });
}

export function useTestInstanceOidcConfigMutation() {
  return useMutation({
    mutationFn: (issuerUrl: string) => testInstanceOidcConfigApi(issuerUrl),
  });
}

export function useSendTestEmailMutation() {
  return useMutation({
    mutationFn: (to: string) => sendTestEmailApi(to),
  });
}

export function useInstanceVersionQuery() {
  return useQuery<InstanceVersion>({
    queryKey: ["instance-admin", "version"],
    queryFn: fetchInstanceVersion,
    retry: false,
    staleTime: 5 * 60 * 1000,
  });
}

export function useOrganizationsQuery() {
  return useQuery<OrganizationList>({
    queryKey: ["instance-admin", "organizations"],
    queryFn: fetchOrganizations,
    retry: false,
  });
}
