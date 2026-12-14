import { useSession } from "../session/session-context.tsx";

export function useReportScope() {
  const { currentWorkspace, user } = useSession();
  const ownOnly = !currentWorkspace.isAdmin && currentWorkspace.limitPublicProjectData;
  return {
    enabled: !ownOnly || user.id != null,
    key: { viewer: user.id, admin: currentWorkspace.isAdmin, ownOnly },
    userIds: ownOnly && user.id != null ? [user.id] : undefined,
  };
}
