import { type ReactElement, useState } from "react";
import { useTranslation } from "react-i18next";
import {
  AppButton,
  CheckboxFilterDropdown,
  DirectoryStatusFilter,
  DirectorySurfaceMessage,
  DirectoryTable,
  type DirectoryTableColumn,
  DirectoryTableCell,
  PageLayout,
  RadioFilterDropdown,
} from "@opentickly/web-ui";

import { resolveProjectColorValue } from "../../shared/lib/project-colors.ts";
import { useProjectsQuery } from "../../shared/query/web-shell.ts";
import { useSession } from "../../shared/session/session-context.tsx";
import { CloseIcon, PlusIcon, ProjectsIcon, SearchIcon } from "../../shared/ui/icons.tsx";
import type { ProjectStatusFilter } from "../../shared/url-state/projects-location.ts";
import {
  categorizeProject,
  emptyProjectsStateTitle,
  normalizeProjects,
  projectStatusOptions,
} from "./projects-page-helpers.ts";
import { ProjectEditorDialog } from "./ProjectEditorDialog.tsx";
import { useProjectFilters } from "./useProjectFilters.ts";

const memberProjectColumns = (t: (key: string) => string): DirectoryTableColumn[] => [
  { key: "project", label: t("project"), width: "minmax(160px,1fr)" },
  { key: "client", label: t("client"), width: "160px" },
  { key: "timeframe", label: t("timeframe"), width: "140px" },
  { key: "billable-status", label: t("billableStatus"), width: "140px" },
  { key: "team", label: t("team"), width: "100px" },
];

export function MemberProjectsPage({
  statusFilter,
}: {
  statusFilter: ProjectStatusFilter;
}): ReactElement {
  const { t } = useTranslation("projects");
  const { id: workspaceId, onlyAdminsMayCreateProjects } = useSession().currentWorkspace;
  const projectsQuery = useProjectsQuery(workspaceId, "all");
  const [filters, filterDispatch] = useProjectFilters(statusFilter);
  const { filterBillable, filterClientIds, filterName, filterTemplate, selectedStatuses } = filters;
  const accessibleProjects = normalizeProjects(projectsQuery.data);
  const clientOptions = [
    ...new Map(
      accessibleProjects
        .filter((project) => project.client_id != null && project.client_name)
        .map((project) => [project.client_id!, project.client_name!]),
    ),
  ].map(([key, label]) => ({ key, label }));
  const projects = accessibleProjects.filter((project) => {
    if (!selectedStatuses.has(categorizeProject(project))) return false;
    if (filterClientIds.size > 0 && !filterClientIds.has(project.client_id ?? 0)) return false;
    if (filterBillable === "billable" && !project.billable) return false;
    if (filterBillable === "non-billable" && project.billable) return false;
    if (filterTemplate === "template" && !project.template) return false;
    if (filterTemplate === "non-template" && project.template) return false;
    return (project.name ?? "").toLowerCase().includes(filterName.trim().toLowerCase());
  });

  const toolbar = (
    <div className="flex flex-wrap items-center gap-4" data-testid="projects-filter-bar">
      <DirectoryStatusFilter
        onChange={(statuses) => filterDispatch({ type: "SET_STATUSES", statuses })}
        options={projectStatusOptions(t)}
        selected={selectedStatuses}
      />
      <div className="flex flex-wrap items-center gap-3 text-[11px] uppercase tracking-[0.04em] text-[var(--track-text-muted)]">
        <span>{t("filters")}</span>
        <CheckboxFilterDropdown
          clearLabel={t("clearAll")}
          emptyMessage={t("noClientsFound")}
          label={t("client")}
          onClear={() => filterDispatch({ type: "CLEAR_CLIENT_IDS" })}
          onToggle={(id: number) => filterDispatch({ type: "TOGGLE_CLIENT_ID", id })}
          options={clientOptions}
          searchIcon={<SearchIcon className="size-4" />}
          searchPlaceholder={t("searchClients")}
          selected={filterClientIds}
          testId="projects-filter-client"
        />
        <RadioFilterDropdown
          label={t("billable")}
          onChange={(value) => filterDispatch({ type: "SET_BILLABLE", value })}
          options={[
            { key: "all" as const, label: t("all") },
            { key: "billable" as const, label: t("billable") },
            { key: "non-billable" as const, label: t("nonBillable") },
          ]}
          selected={filterBillable}
          testId="projects-filter-billable"
        />
        <RadioFilterDropdown
          label={t("template")}
          onChange={(value) => filterDispatch({ type: "SET_TEMPLATE", value })}
          options={[
            { key: "all" as const, label: t("all") },
            { key: "template" as const, label: t("template") },
            { key: "non-template" as const, label: t("nonTemplate") },
          ]}
          selected={filterTemplate}
          testId="projects-filter-template"
        />
        <div className="relative flex items-center">
          <input
            className="h-9 w-[160px] rounded-[8px] border border-[var(--track-border)] bg-[var(--track-surface-muted)] px-3 text-[12px] normal-case tracking-normal text-white placeholder:text-[var(--track-text-muted)] focus:border-[var(--track-accent)] focus:outline-none"
            data-testid="projects-filter-name"
            onChange={(event) => filterDispatch({ type: "SET_NAME", name: event.target.value })}
            placeholder={t("projectName")}
            type="text"
            value={filterName}
          />
          {filterName.trim() ? (
            <button
              className="absolute right-2 text-[var(--track-text-muted)] hover:text-white"
              onClick={() => filterDispatch({ type: "SET_NAME", name: "" })}
              type="button"
            >
              <CloseIcon className="size-3" />
            </button>
          ) : null}
        </div>
      </div>
    </div>
  );

  return (
    <PageLayout
      headerActions={onlyAdminsMayCreateProjects ? undefined : <MemberCreateProjectButton />}
      title={t("projects")}
      toolbar={toolbar}
      data-testid="projects-page"
    >
      {projectsQuery.isPending ? <DirectorySurfaceMessage message={t("loadingProjects")} /> : null}
      {projectsQuery.isError ? (
        <DirectorySurfaceMessage message={t("unableToLoadProjects")} tone="error" />
      ) : null}
      {!projectsQuery.isPending && !projectsQuery.isError ? (
        <DirectoryTable
          columns={memberProjectColumns(t)}
          rows={projects}
          rowKey={(project) => project.id!}
          renderRow={(project) => (
            <>
              <div className="flex items-center gap-3 overflow-hidden">
                <span
                  className="size-2 shrink-0 rounded-full"
                  data-testid="project-color"
                  style={{ backgroundColor: resolveProjectColorValue(project) }}
                />
                <span
                  className="truncate font-medium"
                  data-testid="project-name"
                  style={{ color: resolveProjectColorValue(project) }}
                >
                  {project.name ?? t("untitledProject")}
                </span>
              </div>
              <DirectoryTableCell>{project.client_name ?? ""}</DirectoryTableCell>
              <DirectoryTableCell>
                {project.current_period?.start_date ?? project.start_date ?? "-"}
              </DirectoryTableCell>
              <DirectoryTableCell>
                {project.billable ? t("billable") : t("nonBillable")}
              </DirectoryTableCell>
              <DirectoryTableCell>
                {project.is_private ? t("private") : t("everyone")}
              </DirectoryTableCell>
            </>
          )}
          emptyIcon={<ProjectsIcon className="size-5" />}
          emptyTitle={emptyProjectsStateTitle(statusFilter)}
          data-empty-testid="projects-empty-state"
          data-testid="projects-list"
          data-row-testid="project-row"
        />
      ) : null}
    </PageLayout>
  );
}

function MemberCreateProjectButton() {
  const { t } = useTranslation("projects");
  const [open, setOpen] = useState(false);
  return (
    <>
      <AppButton onClick={() => setOpen(true)} data-testid="projects-create-button">
        <PlusIcon className="size-3.5" />
        {t("newProject")}
      </AppButton>
      {open ? <ProjectEditorDialog mode="create" onClose={() => setOpen(false)} /> : null}
    </>
  );
}
