import i18n from "../../app/i18n.ts";
import { formatDateKey, formatHours } from "../../features/tracking/overview-data.ts";
import type {
  DashboardAllActivities,
  GithubComTogglTogglApiInternalModelsProject,
  ModelsMostActiveUser,
} from "../../shared/api/generated/public-track/types.gen.ts";

export function buildWeekSummary(
  activities: DashboardAllActivities[],
  weekDays: Date[],
  timezone: string,
) {
  const totalsByDay = new Map<string, number>();

  for (const activity of activities) {
    const dateKey = activity.stop ? formatDateKey(new Date(activity.stop), timezone) : null;
    if (!dateKey) {
      continue;
    }
    totalsByDay.set(dateKey, (totalsByDay.get(dateKey) ?? 0) + resolveDashboardDuration(activity));
  }

  const maxSeconds = Math.max(
    ...weekDays.map((day) => totalsByDay.get(formatDateKey(day, timezone)) ?? 0),
    1800,
  );
  const axisStepSeconds = Math.max(1800, Math.ceil(maxSeconds / 5 / 1800) * 1800);
  const axisMaxSeconds = axisStepSeconds * 5;

  return {
    axisLabels: Array.from({ length: 6 }, (_, index) =>
      formatAxisLabel(axisMaxSeconds - axisStepSeconds * index),
    ),
    axisMaxSeconds,
    days: weekDays.map((day) => {
      const totalSeconds = totalsByDay.get(formatDateKey(day, timezone)) ?? 0;
      const { weekday, date, label } = formatShortAxisDay(day);
      return {
        date,
        heightPercent: Math.max(0, Math.min(100, (totalSeconds / axisMaxSeconds) * 100)),
        label,
        totalSeconds,
        weekday,
      };
    }),
  };
}

export function buildTopProjects(
  activities: DashboardAllActivities[],
  projects: GithubComTogglTogglApiInternalModelsProject[],
) {
  const projectById = new Map(
    projects.map((project) => [
      project.id ?? -1,
      {
        color: project.color?.trim() || "var(--track-accent-secondary)",
        name: project.name?.trim() || "(No project)",
      },
    ]),
  );
  const grouped = new Map<number, { color: string; name: string; totalSeconds: number }>();

  for (const activity of activities) {
    const projectId = activity.project_id ?? 0;
    const project = projectById.get(projectId) ?? {
      color: "var(--track-accent-secondary)",
      name: projectId === 0 ? "Without project" : `Project #${projectId}`,
    };
    const current = grouped.get(projectId) ?? { ...project, totalSeconds: 0 };
    current.totalSeconds += resolveDashboardDuration(activity);
    grouped.set(projectId, current);
  }

  return [...grouped.values()]
    .sort((left, right) => right.totalSeconds - left.totalSeconds)
    .slice(0, 5);
}

export function buildTeamActivity(members: ModelsMostActiveUser[], memberCount: number) {
  const activeCount = members.length;
  return {
    activeCount,
    activeMembers: members.slice(0, 5),
    coveragePercent: Math.max(
      0,
      Math.min(100, Math.round((activeCount / Math.max(memberCount, 1)) * 100)),
    ),
  };
}

export function buildProjectCoverage(activities: DashboardAllActivities[]) {
  const totalSeconds = activities.reduce(
    (sum, activity) => sum + resolveDashboardDuration(activity),
    0,
  );
  const assignedSeconds = activities.reduce(
    (sum, activity) =>
      sum + ((activity.project_id ?? 0) > 0 ? resolveDashboardDuration(activity) : 0),
    0,
  );

  return {
    percent: totalSeconds > 0 ? Math.round((assignedSeconds / totalSeconds) * 100) : 0,
    subtitle:
      totalSeconds > 0
        ? `${formatHours(assignedSeconds)} tracked this week`
        : "No tracked project time yet",
  };
}

function resolveDashboardDuration(activity: DashboardAllActivities): number {
  const duration = activity.duration ?? 0;
  return duration >= 0 ? duration : Math.max(0, Math.floor(Date.now() / 1000) + duration);
}

function formatAxisLabel(totalSeconds: number): string {
  const hours = totalSeconds / 3600;
  if (hours === 0) {
    return "0h";
  }
  return Number.isInteger(hours) ? `${hours}h` : `${Math.floor(hours)}h 30`;
}

function formatShortAxisDay(day: Date): { weekday: string; date: string; label: string } {
  const weekday = new Intl.DateTimeFormat(i18n.language, { weekday: "short" }).format(day);
  const month = String(day.getMonth() + 1).padStart(2, "0");
  const d = String(day.getDate()).padStart(2, "0");
  return { weekday, date: `${month}/${d}`, label: `${weekday} ${month}/${d}` };
}

export function memberTint(index: number): string {
  return [
    "var(--track-chart-palette-1)",
    "var(--track-chart-palette-2)",
    "var(--track-chart-palette-3)",
    "var(--track-accent)",
    "var(--track-chart-palette-4)",
  ][index % 5];
}

export function memberLabel(member: ModelsMostActiveUser, nameById?: Map<number, string>): string {
  return (
    (member.user_id != null ? nameById?.get(member.user_id) : undefined) ||
    member.fullname?.trim() ||
    member.email?.trim() ||
    `User #${member.user_id ?? "?"}`
  );
}

export function initialsForMember(
  member: ModelsMostActiveUser,
  nameById?: Map<number, string>,
): string {
  const label = memberLabel(member, nameById)
    .replace(/[^A-Za-z0-9\u4e00-\u9fa5 ]/g, "")
    .trim();
  return label ? label.slice(0, 1).toUpperCase() : "•";
}
