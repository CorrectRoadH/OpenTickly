import { AppButton, AppInput } from "@opentickly/web-ui";
import { type ReactElement, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

import { WebApiError } from "../../shared/api/web-client.ts";
import {
  useAddProjectMemberMutation,
  useProjectMembersQuery,
  useWorkspaceUsersQuery,
} from "../../shared/query/web-shell.ts";
import { ModalDialog } from "../../shared/ui/ModalDialog.tsx";

type ProjectAddMemberDialogProps = {
  onClose: () => void;
  projectId: number;
  projectName: string;
  workspaceId: number;
};

export function ProjectAddMemberDialog({
  onClose,
  projectId,
  projectName,
  workspaceId,
}: ProjectAddMemberDialogProps): ReactElement {
  const { t } = useTranslation("projects");
  const [search, setSearch] = useState("");
  const membersQuery = useProjectMembersQuery(workspaceId, projectId);
  const usersQuery = useWorkspaceUsersQuery(workspaceId);
  const addMemberMutation = useAddProjectMemberMutation(workspaceId);

  const assignedUserIds = new Set(
    (Array.isArray(membersQuery.data) ? membersQuery.data : []).map((member) => member.user_id),
  );
  const searchTerm = search.trim().toLocaleLowerCase();
  const availableUsers = (usersQuery.data ?? []).filter((user) => {
    if (user.id == null || user.id <= 0 || user.inactive === true || user.is_active === false)
      return false;
    if (assignedUserIds.has(user.id)) return false;
    return (
      !searchTerm ||
      (user.fullname ?? "").toLocaleLowerCase().includes(searchTerm) ||
      (user.email ?? "").toLocaleLowerCase().includes(searchTerm)
    );
  });

  async function addMember(userId: number) {
    try {
      await addMemberMutation.mutateAsync({ projectId, userId });
    } catch (error) {
      toast.error(error instanceof WebApiError ? error.userMessage : t("teamUpdateFailed"));
    }
  }

  return (
    <ModalDialog
      footer={
        <AppButton onClick={onClose} size="sm" type="button" variant="secondary">
          {t("cancel")}
        </AppButton>
      }
      onClose={onClose}
      testId="project-add-member-dialog"
      title={t("addMember")}
      width="max-w-[480px]"
    >
      <p className="mb-3 text-sm text-[var(--track-text-muted)]">{projectName}</p>
      <AppInput
        aria-label={t("searchMembers")}
        onChange={(event) => setSearch(event.target.value)}
        placeholder={t("searchMembers")}
        value={search}
      />

      {membersQuery.isPending || usersQuery.isPending ? (
        <p className="py-4 text-sm text-[var(--track-text-muted)]">{t("loadingMembers")}</p>
      ) : membersQuery.isError || usersQuery.isError ? (
        <p className="py-4 text-sm text-[var(--track-danger-text-strong)]">
          {t("unableToLoadMembers")}
        </p>
      ) : availableUsers.length > 0 ? (
        <ul className="mt-3 max-h-64 divide-y divide-[var(--track-border)] overflow-y-auto">
          {availableUsers.map((user) => (
            <li className="flex items-center justify-between gap-3 py-2" key={user.id}>
              <span className="min-w-0">
                <span className="block truncate text-sm text-[var(--track-text)]">
                  {user.fullname || user.email || `User ${user.id}`}
                </span>
                {user.email ? (
                  <span className="block truncate text-xs text-[var(--track-text-muted)]">
                    {user.email}
                  </span>
                ) : null}
              </span>
              <AppButton
                disabled={addMemberMutation.isPending || membersQuery.isFetching}
                onClick={() => void addMember(user.id!)}
                size="sm"
                type="button"
              >
                {t("add")}
              </AppButton>
            </li>
          ))}
        </ul>
      ) : (
        <p className="py-4 text-sm text-[var(--track-text-muted)]">
          {t("noMatchingWorkspaceMembers")}
        </p>
      )}
    </ModalDialog>
  );
}
