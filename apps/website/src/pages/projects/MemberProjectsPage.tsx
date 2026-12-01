import type { ReactElement } from "react";
import { useTranslation } from "react-i18next";
import { PageLayout } from "@opentickly/web-ui";

import { useProjectsQuery } from "../../shared/query/web-shell.ts";
import { useSession } from "../../shared/session/session-context.tsx";
import type { ProjectStatusFilter } from "../../shared/url-state/projects-location.ts";
import { normalizeProjects } from "./projects-page-helpers.ts";

export function MemberProjectsPage({
  statusFilter,
}: {
  statusFilter: ProjectStatusFilter;
}): ReactElement {
  const { t } = useTranslation("projects");
  const workspaceId = useSession().currentWorkspace.id;
  const projectsQuery = useProjectsQuery(workspaceId, "all");
  const projects = normalizeProjects(projectsQuery.data).filter((project) => {
    if (statusFilter === "archived") return project.active === false;
    if (statusFilter !== "all") return project.active !== false;
    return true;
  });

  return (
    <PageLayout title={t("projects")} data-testid="projects-page">
      {projectsQuery.isPending ? <p>{t("loadingProjects")}</p> : null}
      {projectsQuery.isError ? <p>{t("unableToLoadProjects")}</p> : null}
      <ul className="space-y-2 px-5 py-5" data-testid="projects-list">
        {projects.map((project) => (
          <li key={project.id} className="rounded-lg border border-[var(--track-border)] px-4 py-3">
            <span className="font-medium">{project.name ?? t("untitledProject")}</span>
            {project.client_name ? (
              <span className="ml-3 text-[var(--track-text-muted)]">{project.client_name}</span>
            ) : null}
          </li>
        ))}
      </ul>
    </PageLayout>
  );
}
