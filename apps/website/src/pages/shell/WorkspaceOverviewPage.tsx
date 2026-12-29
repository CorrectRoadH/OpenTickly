import { type ReactElement, type ReactNode, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useQueryClient } from "@tanstack/react-query";
import { Cell, Pie, PieChart } from "recharts";
import { AppButton, PageLayout, SurfaceCard } from "@opentickly/web-ui";
import { useTranslation } from "react-i18next";
import { formatClockDuration, getCurrentWeekDays } from "../../features/tracking/overview-data.ts";
import { useUserPreferences } from "../../shared/query/useUserPreferences.ts";
import {
  useProjectsQuery,
  useWorkspaceAllActivitiesQuery,
  useWorkspaceUsersQuery,
  useWorkspaceMostActiveQuery,
  useWorkspaceTopActivityQuery,
} from "../../shared/query/web-shell.ts";
import { useSession } from "../../shared/session/session-context.tsx";
import { InviteMemberDialog } from "../members/InviteMemberDialog.tsx";
import { OverviewWeekChart } from "./OverviewWeekChart.tsx";
import {
  buildWeekSummary,
  buildTopProjects,
  buildTeamActivity,
  buildProjectCoverage,
  memberTint,
  memberLabel,
  initialsForMember,
} from "./workspace-overview-data.ts";

export function WorkspaceOverviewPage(): ReactElement {
  const { t } = useTranslation("reports");
  const { beginningOfWeek, durationFormat } = useUserPreferences();
  const session = useSession();
  const isAdmin = session.currentWorkspace.isAdmin;
  const workspaceId = session.currentWorkspace.id;
  const memberCount = session.currentOrganization?.userCount ?? 1;
  const weekDays = getCurrentWeekDays(beginningOfWeek);
  const timezone = session.user.timezone ?? "UTC";
  const weekStartSeconds = Math.floor(weekDays[0].getTime() / 1000);
  const projectsQuery = useProjectsQuery(workspaceId, "all");
  const allActivitiesQuery = useWorkspaceAllActivitiesQuery(workspaceId);
  const topActivityQuery = useWorkspaceTopActivityQuery(workspaceId, weekStartSeconds);
  const mostActiveQuery = useWorkspaceMostActiveQuery(workspaceId, weekStartSeconds);
  const usersQuery = useWorkspaceUsersQuery(workspaceId);
  const memberNameById = new Map<number, string>();
  for (const user of usersQuery.data ?? []) {
    const name = user.fullname?.trim() || user.email?.trim();
    if (user.id != null && name) memberNameById.set(user.id, name);
  }
  const projects = projectsQuery.data ?? [];
  const weekSummary = buildWeekSummary(allActivitiesQuery.data ?? [], weekDays, timezone);
  const topProjects = buildTopProjects(topActivityQuery.data ?? [], projects);
  const teamActivity = buildTeamActivity(mostActiveQuery.data ?? [], memberCount);
  const projectCoverage = buildProjectCoverage(topActivityQuery.data ?? []);
  const [inviteDialogOpen, setInviteDialogOpen] = useState(false);
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const handleRefreshCharts = () => {
    void queryClient.invalidateQueries({
      predicate: (query) => {
        const key = query.queryKey[0];
        return typeof key === "string" && key.startsWith("workspace-dashboard-");
      },
    });
  };
  const handleViewReports = () => {
    void navigate({ to: `/workspaces/${workspaceId}/reports` });
  };
  return (
    <>
      <PageLayout
        data-testid="workspace-overview-page"
        headerActions={
          <AppButton onClick={handleRefreshCharts} type="button" variant="secondary">
            {t("refreshData")}
          </AppButton>
        }
        title={isAdmin ? t("adminOverview") : t("navigation:overview")}
      >
        <div className="px-5 py-5" data-testid="workspace-overview-content">
          <div
            className="grid items-start gap-5 lg:grid-cols-[minmax(0,1.8fr)_minmax(280px,1fr)] xl:grid-cols-[minmax(0,2fr)_minmax(320px,1fr)]"
            data-testid="workspace-overview-grid"
          >
            <div className="flex flex-col gap-5">
              <OverviewSurface className="lg:min-h-[240px]">
                <div className="flex h-full flex-col gap-4">
                  <OverviewCardHeader
                    actionLabel={t("openReports")}
                    onAction={handleViewReports}
                    title={t("thisWeekSummary")}
                  />
                  <div className="flex-1 border-t border-[var(--track-border)] pt-4">
                    <OverviewWeekChart
                      axisLabels={weekSummary.axisLabels}
                      axisMaxSeconds={weekSummary.axisMaxSeconds}
                      days={weekSummary.days}
                    />
                  </div>
                  <div className="flex flex-wrap items-center justify-center gap-x-4 gap-y-2 pt-0.5 text-[11px] text-[var(--track-text-muted)]">
                    <LegendSwatch color="var(--track-accent)" label={t("billable")} />
                    <LegendSwatch color="var(--track-accent-strong)" label={t("nonBillable")} />
                  </div>
                </div>
              </OverviewSurface>

              <OverviewSurface className="lg:min-h-[196px]">
                <div className="flex h-full flex-col gap-4">
                  <OverviewCardHeader
                    actionLabel={t("openReports")}
                    onAction={handleViewReports}
                    title={t("teamActivity")}
                  />
                  <div className="flex-1 border-t border-[var(--track-border)] pt-4">
                    <div className="grid gap-4 lg:grid-cols-[108px_minmax(0,1fr)_104px]">
                      <StatRing
                        accent="var(--track-accent-secondary)"
                        percent={teamActivity.coveragePercent}
                        size={74}
                        innerSize={50}
                        subtitle={`${teamActivity.activeCount} of ${memberCount} members tracking`}
                        title={`${teamActivity.coveragePercent}%`}
                      />
                      <div className="space-y-2">
                        <p className="text-[11px] font-semibold uppercase tracking-[0.04em] text-[var(--track-text-muted)]">
                          {t("tracking")}
                        </p>
                        {teamActivity.activeMembers.length > 0 ? (
                          <div className="space-y-2">
                            {teamActivity.activeMembers.slice(0, 2).map((member, index) => (
                              <div
                                className="flex items-center gap-2"
                                key={`${member.user_id ?? index}`}
                              >
                                <span
                                  className="inline-flex size-6 items-center justify-center rounded-full text-[11px] font-semibold text-[var(--track-surface)]"
                                  style={{ backgroundColor: memberTint(index + 2) }}
                                >
                                  {initialsForMember(member, memberNameById)}
                                </span>
                                <div className="min-w-0">
                                  <p className="truncate text-[14px] text-white">
                                    {memberLabel(member, memberNameById)}
                                  </p>
                                  <p className="text-[12px] leading-4 text-[var(--track-text-muted)]">
                                    {formatClockDuration(member.duration ?? 0, durationFormat)}
                                  </p>
                                </div>
                              </div>
                            ))}
                          </div>
                        ) : (
                          <OverviewEmptyState message={t("noActiveMembersYet")} />
                        )}
                      </div>
                      <div className="space-y-2">
                        <p className="text-[11px] font-semibold uppercase tracking-[0.04em] text-[var(--track-text-muted)]">
                          {t("notTracking")}
                        </p>
                        <p className="text-[12px] leading-4 text-[var(--track-text-muted)]">
                          {t("membersIdle", {
                            count: Math.max(memberCount - teamActivity.activeCount, 0),
                          })}
                        </p>
                      </div>
                    </div>
                    {isAdmin ? (
                      <div className="space-y-2 pt-4">
                        <p className="text-[12px] leading-4 text-[var(--track-text-muted)]">
                          {t("bringYourTeamIn")}
                        </p>
                        <AppButton
                          onClick={() => setInviteDialogOpen(true)}
                          size="sm"
                          type="button"
                        >
                          {t("inviteTeammates")}
                        </AppButton>
                      </div>
                    ) : null}
                  </div>
                </div>
              </OverviewSurface>
            </div>

            <div className="flex flex-col gap-5">
              <OverviewSurface className="lg:min-h-[168px]">
                <div className="flex h-full flex-col gap-4">
                  <div className="space-y-2">
                    <p className="text-[11px] font-semibold uppercase tracking-[0.04em] text-[var(--track-text-muted)]">
                      {t("teamSize")}
                    </p>
                    <p className="text-[14px] font-semibold text-white">
                      {t("membersInOrganization", { count: memberCount })}
                    </p>
                    <p className="max-w-[260px] text-[12px] leading-4 text-[var(--track-text-muted)]">
                      {t("insightsImprove")}
                    </p>
                  </div>
                  {isAdmin ? (
                    <AppButton
                      onClick={() => void navigate({ to: `/workspaces/${workspaceId}/members` })}
                      type="button"
                      variant="secondary"
                    >
                      {t("viewMembers")}
                    </AppButton>
                  ) : null}
                </div>
              </OverviewSurface>

              <OverviewSurface className="lg:min-h-[156px]">
                <div className="flex h-full flex-col gap-4">
                  <OverviewCardHeader
                    actionLabel={t("openReports")}
                    onAction={handleViewReports}
                    title={t("topProjectsThisWeek")}
                  />
                  {topProjects.length > 0 ? (
                    <div className="space-y-2 border-t border-[var(--track-border)] pt-4">
                      {topProjects.map((project) => (
                        <div className="flex items-center gap-2 text-[14px]" key={project.name}>
                          <span
                            className="size-[5px] shrink-0 rounded-full"
                            style={{ backgroundColor: project.color }}
                          />
                          <span className="min-w-0 flex-1 truncate text-white">{project.name}</span>
                          <span className="text-[12px] leading-4 text-[var(--track-text-muted)]">
                            {formatClockDuration(project.totalSeconds, durationFormat)}
                          </span>
                        </div>
                      ))}
                    </div>
                  ) : (
                    <div className="border-t border-[var(--track-border)] pt-4">
                      <OverviewEmptyState message={t("noTrackedProjectsYet")} />
                    </div>
                  )}
                </div>
              </OverviewSurface>

              <OverviewSurface className="lg:min-h-[170px]">
                <div className="flex h-full flex-col gap-4">
                  <OverviewCardHeader
                    actionLabel={t("openReports")}
                    onAction={handleViewReports}
                    title={t("timeTrackedToProjects")}
                  />
                  <div className="flex-1 border-t border-[var(--track-border)] pt-4">
                    <StatRing
                      accent="var(--track-warning-text-strong)"
                      percent={projectCoverage.percent}
                      size={84}
                      innerSize={58}
                      subtitle={projectCoverage.subtitle}
                      title={`${projectCoverage.percent}%`}
                    />
                  </div>
                  <AppButton
                    onClick={() => void navigate({ to: `/workspaces/${workspaceId}/projects` })}
                    size="sm"
                    type="button"
                    variant="secondary"
                  >
                    {t("manageProjects")}
                  </AppButton>
                </div>
              </OverviewSurface>
            </div>
          </div>
        </div>
      </PageLayout>

      {inviteDialogOpen ? <InviteMemberDialog onClose={() => setInviteDialogOpen(false)} /> : null}
    </>
  );
}

function OverviewSurface({
  children,
  className = "",
}: {
  children: ReactNode;
  className?: string;
}): ReactElement {
  return <SurfaceCard className={`h-full px-5 py-5 ${className}`}>{children}</SurfaceCard>;
}

function OverviewCardHeader({
  actionLabel,
  onAction,
  title,
}: {
  actionLabel?: string;
  onAction?: () => void;
  title: string;
}): ReactElement {
  return (
    <div className="flex items-center justify-between gap-3">
      <h2 className="text-[14px] font-semibold text-white">{title}</h2>
      {actionLabel && onAction ? (
        <AppButton onClick={onAction} size="sm" type="button" variant="secondary">
          {actionLabel}
        </AppButton>
      ) : null}
    </div>
  );
}

function LegendSwatch({ color, label }: { color: string; label: string }): ReactElement {
  return (
    <span className="inline-flex items-center gap-1.5">
      <svg fill="none" height={6} viewBox="0 0 16 6" width={16}>
        <rect fill={color} height={6} rx={3} width={16} />
      </svg>
      <span>{label}</span>
    </span>
  );
}

function StatRing({
  accent,
  percent,
  innerSize,
  size,
  subtitle,
  title,
}: {
  accent: string;
  percent: number;
  innerSize: number;
  size: number;
  subtitle: string;
  title: string;
}): ReactElement {
  const [hovered, setHovered] = useState(false);
  const clamped = Math.max(0, Math.min(100, percent));
  const outerRadius = size / 2;
  const innerRadius = innerSize / 2;
  const data = [
    { name: "filled", value: clamped, fill: accent },
    { name: "empty", value: 100 - clamped, fill: "var(--track-border)" },
  ];

  return (
    <div className="flex flex-col items-center justify-center gap-2">
      <div
        className="relative"
        style={{ width: size, height: size }}
        onMouseEnter={() => setHovered(true)}
        onMouseLeave={() => setHovered(false)}
      >
        {hovered ? (
          <div className="pointer-events-none absolute -top-9 left-1/2 z-20 -translate-x-1/2 whitespace-nowrap rounded-md bg-[var(--track-tooltip-surface)] px-2.5 py-1.5 text-[11px] font-medium text-white shadow-[0_4px_12px_var(--track-shadow-tooltip)]">
            <span className="font-semibold">{title}</span>
            <span className="ml-1.5 text-[var(--track-text-soft)]">{subtitle}</span>
          </div>
        ) : null}
        <PieChart height={size} width={size}>
          <Pie
            cx="50%"
            cy="50%"
            data={data}
            dataKey="value"
            innerRadius={innerRadius}
            isAnimationActive={false}
            outerRadius={outerRadius}
            paddingAngle={0}
            startAngle={90}
            endAngle={-270}
            stroke="none"
          >
            {data.map((entry, index) => (
              <Cell fill={entry.fill} key={entry.name ?? index} stroke="none" />
            ))}
          </Pie>
        </PieChart>
        <div className="pointer-events-none absolute inset-0 grid place-items-center text-[14px] font-semibold text-white">
          {title}
        </div>
      </div>
      <p className="text-center text-[11px] leading-4 text-[var(--track-text-muted)]">{subtitle}</p>
    </div>
  );
}

function OverviewEmptyState({ message }: { message: string }): ReactElement {
  return <p className="text-[12px] leading-4 text-[var(--track-text-muted)]">{message}</p>;
}
