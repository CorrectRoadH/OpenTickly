import { WebApiError } from "./web-client.ts";
import * as admin from "./admin/index.ts";
import type {
  ListInstanceUsersQuery,
  UpdateInstanceConfigRequest,
  InstanceUserList,
  InstanceVersion,
  InstanceConfig,
  InstanceOidcConfig,
  OidcDiscoveryResult,
  OrganizationList,
  TestEmailResult,
  UpdateInstanceOidcConfigRequest,
} from "./generated/admin/types.gen.ts";
export type {
  InstanceVersion,
  InstanceOidcConfig,
  OidcDiscoveryResult,
  TestEmailResult,
  UpdateInstanceOidcConfigRequest,
};

function isHTMLDocument(body: string): boolean {
  const head = body.trimStart().slice(0, 200).toLowerCase();
  return head.startsWith("<!doctype html") || head.startsWith("<html");
}

async function unwrapAdmin<T>(
  pending: Promise<{ data: T | undefined; error: unknown; response?: Response }>,
): Promise<T> {
  const { data, error, response } = await pending;
  if (error === undefined && data !== undefined) return data;
  if (error instanceof Error) throw error;
  let message = response?.statusText || `HTTP ${response?.status ?? 0}`;
  if (typeof error === "string" && error && !isHTMLDocument(error)) message = error;
  if (
    error &&
    typeof error === "object" &&
    "message" in error &&
    typeof error.message === "string" &&
    error.message
  )
    message = error.message;
  throw new WebApiError(message, response?.status ?? 0, { message });
}

export function fetchInstanceUsers(query?: ListInstanceUsersQuery): Promise<InstanceUserList> {
  return unwrapAdmin(admin.listInstanceUsers({ query }));
}

export function disableInstanceUserApi(userId: number) {
  return unwrapAdmin(admin.disableInstanceUser({ path: { user_id: userId } }));
}

export function restoreInstanceUserApi(userId: number) {
  return unwrapAdmin(admin.restoreInstanceUser({ path: { user_id: userId } }));
}

export function fetchInstanceConfig(): Promise<InstanceConfig> {
  return unwrapAdmin(admin.getInstanceConfig());
}

export function updateInstanceConfigApi(
  body: UpdateInstanceConfigRequest,
): Promise<InstanceConfig> {
  return unwrapAdmin(admin.updateInstanceConfig({ body }));
}

export function fetchOrganizations(): Promise<OrganizationList> {
  return unwrapAdmin(admin.listOrganizations());
}

export function fetchInstanceVersion(): Promise<InstanceVersion> {
  return unwrapAdmin(admin.getInstanceVersion());
}

export function fetchInstanceOidcConfig(): Promise<InstanceOidcConfig> {
  return unwrapAdmin(admin.getInstanceOidcConfig());
}

export function updateInstanceOidcConfigApi(
  body: UpdateInstanceOidcConfigRequest,
): Promise<InstanceOidcConfig> {
  return unwrapAdmin(admin.updateInstanceOidcConfig({ body }));
}

export function testInstanceOidcConfigApi(issuerUrl: string): Promise<OidcDiscoveryResult> {
  return unwrapAdmin(admin.testInstanceOidcConfig({ body: { issuer_url: issuerUrl } }));
}

export function sendTestEmailApi(to: string): Promise<TestEmailResult> {
  return unwrapAdmin(admin.sendTestEmail({ body: { to } }));
}
