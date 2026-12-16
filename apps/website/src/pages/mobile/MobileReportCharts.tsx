import { useState, useRef, useLayoutEffect } from "react";
import { useTranslation } from "react-i18next";
import type { WeeklyDataRow } from "../../shared/api/generated/public-reports/types.gen.ts";
import { formatClockDuration, type DurationFormat } from "../../features/tracking/overview-data.ts";
import { resolveProjectColorValue } from "../../shared/lib/project-colors.ts";
import { ChevronRightIcon } from "../../shared/ui/icons.tsx";
import type { ReportsDayRow } from "../shell/reports-page-data.ts";

type Props = {
  rows: WeeklyDataRow[];
  days: ReportsDayRow[];
  format: DurationFormat;
  total: number;
};

export function MobileReportDays({ days, format }: Pick<Props, "days" | "format">) {
  const { t } = useTranslation("mobile");
  const max = Math.max(1, ...days.map((day) => day.seconds));
  const [index, setIndex] = useState<number>();
  const active = days[index ?? days.findIndex((day) => day.seconds === max)] ?? days[0];
  const list = useRef<HTMLOListElement>(null);
  useLayoutEffect(() => {
    const node = list.current;
    const selected = node?.querySelector<HTMLElement>('[aria-pressed="true"]');
    if (node && selected && node.scrollWidth > node.clientWidth)
      node.scrollLeft +=
        selected.getBoundingClientRect().left -
        node.getBoundingClientRect().left -
        (node.clientWidth - selected.offsetWidth) / 2;
  }, [active]);
  return (
    <figure>
      <figcaption className="flex flex-wrap justify-between gap-1 text-sm font-semibold">
        {t("reportDaily")}
        <span role="status" className="tabular-nums">
          {active?.label} · {formatClockDuration(active?.seconds ?? 0, format)}
        </span>
      </figcaption>
      <ol
        ref={list}
        className="flex gap-0.5 overflow-x-auto py-3 text-center text-[11px] tabular-nums"
        aria-label={t("reportDaily")}
      >
        {days.map((day, i) => (
          <li
            key={day.label}
            className="min-w-0 flex-1"
            style={{ minWidth: days.length > 7 ? 44 : undefined }}
          >
            <button
              type="button"
              aria-pressed={active === day}
              aria-label={day.label + " " + formatClockDuration(day.seconds, format)}
              onClick={() => setIndex(i)}
              className="flex w-full flex-col items-center gap-1 rounded-md py-1 outline-offset-[-2px] aria-pressed:bg-[var(--track-accent-tint)] aria-pressed:font-bold"
            >
              <span
                className="flex h-28 w-full items-end justify-center border-y border-[var(--track-border)]"
                aria-hidden="true"
              >
                <span
                  className="w-3/5 max-w-12 rounded-t bg-[var(--track-accent)]"
                  style={{ height: day.seconds ? `max(2px, ${(100 * day.seconds) / max}%)` : "0%" }}
                />
              </span>
              <span className="flex min-h-9 flex-col [overflow-wrap:anywhere]">
                {day.label.split(" ").map((part) => (
                  <span key={part}>{part}</span>
                ))}
              </span>
            </button>
          </li>
        ))}
      </ol>
    </figure>
  );
}

function groupRows(rows: WeeklyDataRow[], byClient: boolean, noProject: string, noClient: string) {
  const groups = new Map<
    string,
    {
      key: string;
      name: string;
      client: string;
      color: string;
      seconds: number;
      rows: WeeklyDataRow[];
    }
  >();
  for (const row of rows) {
    const client = row.client_name?.trim() || "";
    const project = row.project_id === 0 ? noProject : row.project_name?.trim() || noProject;
    const key = byClient ? client : String(row.project_id ?? JSON.stringify([project, client]));
    const name = byClient ? client || noClient : project;
    const group = groups.get(key) ?? {
      key,
      name,
      client: byClient ? "" : client,
      color: resolveProjectColorValue({
        name: byClient ? name : key,
        color: byClient ? undefined : (row.project_hex_color ?? row.project_color),
      }),
      seconds: 0,
      rows: [] as WeeklyDataRow[],
    };
    group.seconds += row.seconds?.reduce((sum, value) => sum + value, 0) ?? 0;
    group.rows.push(row);
    groups.set(key, group);
  }
  return [...groups.values()]
    .filter((group) => group.seconds > 0)
    .sort((a, b) => b.seconds - a.seconds);
}

function Detail({ rows, days, format }: Omit<Props, "total">) {
  const { t } = useTranslation("mobile");
  return (
    <div
      className="space-y-2 bg-[var(--track-surface)] p-3 text-sm tabular-nums"
      data-testid="mobile-report-detail"
    >
      <h3 className="font-medium">{t("reportDaily")}</h3>
      {days.map((day, index) => {
        const seconds = rows.reduce((sum, row) => sum + (row.seconds?.[index] ?? 0), 0);
        return seconds > 0 ? (
          <div className="flex justify-between" key={day.label}>
            <span>{day.label}</span>
            <span>{formatClockDuration(seconds, format)}</span>
          </div>
        ) : null;
      })}
      <h3 className="border-t border-[var(--track-border)] pt-2 font-medium">
        {t("reportMembers")}
      </h3>
      {rows.map((row) => (
        <div key={row.user_id} className="flex justify-between gap-2">
          <span className="[overflow-wrap:anywhere]">{row.user_name || t("untitled")}</span>
          <span className="shrink-0">
            {formatClockDuration(row.seconds?.reduce((sum, value) => sum + value, 0) ?? 0, format)}
          </span>
        </div>
      ))}
    </div>
  );
}

export function MobileReportShares({ rows, days, format, total }: Props) {
  const { t } = useTranslation("mobile");
  const [byClient, setByClient] = useState(false);
  const [selected, setSelected] = useState<string | null>(null);
  const groups = groupRows(rows, byClient, t("noProject"), t("reportNoClient"));
  let end = 0;
  const stops = groups.map((group) => {
    const start = end;
    end += (group.seconds / total) * 100;
    return `${group.color} ${start}% ${end}%`;
  });
  if (!groups.length) return null;
  return (
    <section className="space-y-3">
      <div className="grid grid-cols-2 rounded-xl bg-[var(--track-panel)] p-1 text-sm">
        {(["reportProjects", "reportClients"] as const).map((key) => (
          <button
            key={key}
            type="button"
            aria-pressed={byClient === (key === "reportClients")}
            className="min-h-11 rounded-lg aria-pressed:bg-[var(--track-accent-tint)] aria-pressed:font-semibold"
            onClick={() => {
              setByClient(key === "reportClients");
              setSelected(null);
            }}
          >
            {t(key)}
          </button>
        ))}
      </div>
      <div
        aria-hidden="true"
        className="mx-auto grid size-44 place-items-center rounded-full"
        style={{ background: `conic-gradient(${stops.join(", ")})` }}
      >
        <div className="grid size-28 place-items-center rounded-full bg-[var(--track-surface)] text-sm font-semibold tabular-nums">
          {formatClockDuration(total, format)}
        </div>
      </div>
      <ul className="divide-y divide-[var(--track-border)] rounded-xl bg-[var(--track-panel)]">
        {groups.map((group) => {
          const open = selected === group.key;
          const label = (
            <>
              <span
                className="size-2 shrink-0 rounded-full"
                style={{ backgroundColor: group.color }}
              />
              <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">
                {group.name}
                {group.client && (
                  <span className="block text-xs text-[var(--track-text-muted)]">
                    {group.client}
                  </span>
                )}
              </span>
              <span className="text-xs text-[var(--track-text-muted)]">
                {((100 * group.seconds) / total).toFixed(2)}%
              </span>
              <span>{formatClockDuration(group.seconds, format)}</span>
            </>
          );
          const layout =
            "flex w-full min-h-12 items-center gap-2 px-2 py-2 text-left text-sm tabular-nums";
          return (
            <li key={group.key}>
              {byClient ? (
                <div className={layout}>{label}</div>
              ) : (
                <button
                  type="button"
                  className={layout}
                  aria-expanded={open}
                  onClick={() => setSelected(open ? null : group.key)}
                >
                  {label}
                  <ChevronRightIcon className={open ? "size-4 rotate-90" : "size-4"} />
                </button>
              )}
              {open && !byClient && <Detail rows={group.rows} days={days} format={format} />}
            </li>
          );
        })}
      </ul>
    </section>
  );
}
