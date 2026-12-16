import { useState, type ReactElement } from "react";
import { useTranslation } from "react-i18next";
import { formatDateKey } from "../../features/tracking/overview-data.ts";
import { useUserPreferences } from "../../shared/query/useUserPreferences.ts";
import { useWorkspaceWeeklyReportQuery } from "../../shared/query/web-shell.ts";
import { useSession } from "../../shared/session/session-context.tsx";
import { buildReportsPageModel } from "../shell/reports-page-data.ts";
import { MobileReportDays, MobileReportShares } from "./MobileReportCharts.tsx";
import { MobileReportPeriod, reportRange, type Period } from "./MobileReportPeriod.tsx";

export function MobileReportPage(): ReactElement {
  const { t } = useTranslation("mobile");
  const { t: reportT } = useTranslation("reports");
  const { beginningOfWeek, durationFormat } = useUserPreferences();
  const { user, currentWorkspace } = useSession();
  const timezone = user.timezone ?? "UTC";
  const today = formatDateKey(new Date(), timezone);
  const [anchor, setAnchor] = useState<string>();
  const [period, setPeriod] = useState<Period>("reportWeek");
  const date = anchor ?? today;
  const range = reportRange(period, date, beginningOfWeek);
  const query = useWorkspaceWeeklyReportQuery(currentWorkspace.id, range);
  const model = buildReportsPageModel({
    ...range,
    report: query.data,
    timezone,
    weekStartsOn: beginningOfWeek,
    durationFormat,
    currency: currentWorkspace.defaultCurrency ?? undefined,
  });
  return (
    <div className="flex min-w-0 flex-col gap-3 px-3 pb-4" data-testid="mobile-report-page">
      <MobileReportPeriod
        date={date}
        today={today}
        period={period}
        weekStartsOn={beginningOfWeek}
        onPeriod={setPeriod}
        onDate={setAnchor}
      />
      {query.isPending && (
        <p role="status" className="py-8 text-center">
          {t("loading")}
        </p>
      )}
      {query.isError && (
        <p role="alert" className="py-8 text-center">
          {reportT("reportsDataUnavailable")}
        </p>
      )}
      {query.isSuccess &&
        (model.totalSeconds > 0 ? (
          <div
            key={[currentWorkspace.id, range.startDate, range.endDate].join(":")}
            className="min-w-0 space-y-4"
          >
            <dl className="grid grid-cols-2 gap-x-3 px-1" data-testid="reports-summary-metrics">
              {model.metrics.map(({ titleKey, value }) => (
                <div
                  key={titleKey}
                  className={`min-w-0 border-b border-[var(--track-border)] py-2 ${titleKey === "totalHours" || titleKey === "averageDailyHours" ? "col-span-2" : ""}`}
                >
                  <dt className="text-xs font-medium text-[var(--track-text-muted)]">
                    {reportT(titleKey)}
                  </dt>
                  <dd
                    className={`break-words tabular-nums ${titleKey === "totalHours" ? "text-center text-3xl tracking-tight" : "text-lg"}`}
                  >
                    {value}
                  </dd>
                </div>
              ))}
            </dl>
            <MobileReportDays days={model.weekRows} format={durationFormat} />
            <MobileReportShares
              days={model.weekRows}
              format={durationFormat}
              rows={query.data?.report ?? []}
              total={model.totalSeconds}
            />
          </div>
        ) : (
          <p
            role="status"
            className="py-12 text-center text-sm"
            data-testid="mobile-report-empty-state"
          >
            {t("reportEmpty")}
          </p>
        ))}
    </div>
  );
}
