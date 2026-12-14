import type { GithubComTogglTogglApiInternalModelsProject } from "../../shared/api/generated/public-track/types.gen.ts";
import type { ProjectStatusFilter } from "../../shared/url-state/projects-location.ts";
import type { DurationFormat } from "../../features/tracking/overview-data.ts";
import { formatClockDuration } from "../../features/tracking/overview-data.ts";
import type { ProjectCategory } from "./useProjectFilters.ts";

export const projectStatusOptions = (
  t: (key: string) => string,
): { label: string; value: ProjectCategory }[] => [
  { label: t("upcoming"), value: "upcoming" },
  { label: t("active"), value: "active" },
  { label: t("archived"), value: "archived" },
  { label: t("ended"), value: "ended" },
];

export function categorizeProject(
  project: GithubComTogglTogglApiInternalModelsProject,
): ProjectCategory {
  if (project.active === false) return "archived";
  const now = new Date().toISOString().slice(0, 10);
  if (project.start_date && project.start_date > now) return "upcoming";
  if (project.end_date && project.end_date < now) return "ended";
  return "active";
}

export function normalizeProjects(data: unknown): GithubComTogglTogglApiInternalModelsProject[] {
  if (Array.isArray(data)) {
    return data as GithubComTogglTogglApiInternalModelsProject[];
  }

  if (hasProjectArray(data, "projects")) {
    return data.projects;
  }

  if (hasProjectArray(data, "data")) {
    return data.data;
  }

  return [];
}

export function formatProjectHours(
  project: GithubComTogglTogglApiInternalModelsProject,
  durationFormat: DurationFormat,
): string {
  const seconds = project.actual_seconds ?? Math.round((project.actual_hours ?? 0) * 3600);
  return formatClockDuration(seconds, durationFormat);
}

export function emptyProjectsStateTitle(statusFilter: ProjectStatusFilter): string {
  if (statusFilter === "archived") {
    return "No archived projects in this workspace yet.";
  }

  if (statusFilter === "active") {
    return "No active projects match this view.";
  }

  return "No projects in this workspace yet.";
}

function hasProjectArray(
  value: unknown,
  key: "data" | "projects",
): value is Record<typeof key, GithubComTogglTogglApiInternalModelsProject[]> {
  return (
    Boolean(value) &&
    typeof value === "object" &&
    Array.isArray((value as Record<string, unknown>)[key])
  );
}
