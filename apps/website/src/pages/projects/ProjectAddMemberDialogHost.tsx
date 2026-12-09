import { type ReactElement, useEffect } from "react";

import { ProjectAddMemberDialog } from "./ProjectAddMemberDialog.tsx";
import {
  closeProjectMemberDialog,
  useProjectMemberDialogStore,
} from "./project-member-dialog-store.ts";

export function ProjectAddMemberDialogHost({
  workspaceId,
}: {
  workspaceId: number;
}): ReactElement | null {
  const project = useProjectMemberDialogStore((state) => state.project);

  useEffect(() => closeProjectMemberDialog, [workspaceId]);

  if (project == null) return null;

  return (
    <ProjectAddMemberDialog
      onClose={closeProjectMemberDialog}
      projectId={project.id}
      projectName={project.name}
      workspaceId={workspaceId}
    />
  );
}
