import type { SavedWeeklyReportData } from "../../shared/api/generated/public-reports/types.gen.ts";
import { resolveProjectColorValue } from "../../shared/lib/project-colors.ts";

export type ProfitRow = {
  amount: number;
  color: string;
  cost: number;
  members: ProfitMemberRow[];
  name: string;
  profit: number;
};

type ProfitMemberRow = {
  amount: number;
  cost: number;
  name: string;
  profit: number;
};

export type DayAmounts = {
  amount: number;
  cost: number;
  label: string;
  profit: number;
};

export function buildProfitRows(
  report: SavedWeeklyReportData | undefined,
  projectColorById: Map<number, string>,
): ProfitRow[] {
  if (!report?.report?.length) return [];

  const projectMap = new Map<
    string,
    {
      amount: number;
      color: string;
      cost: number;
      members: Map<string, { amount: number; cost: number; name: string }>;
      name: string;
    }
  >();

  for (const row of report.report) {
    const name = row.project_name?.trim() || "(No project)";
    const memberName = row.user_name?.trim() || `User ${row.user_id ?? 0}`;
    const existing = projectMap.get(name) ?? {
      amount: 0,
      color: resolveProjectColorValue({
        color:
          row.project_hex_color ??
          row.project_color ??
          (row.project_id ? projectColorById.get(row.project_id) : undefined),
        name,
      }),
      cost: 0,
      members: new Map(),
      name,
    };

    const billableCents = (row.billable_amounts_in_cents ?? []).reduce((s, v) => s + v, 0);
    const amountDollars = billableCents / 100;
    existing.amount += amountDollars;

    const memberAcc = existing.members.get(memberName) ?? {
      amount: 0,
      cost: 0,
      name: memberName,
    };
    memberAcc.amount += amountDollars;
    existing.members.set(memberName, memberAcc);
    projectMap.set(name, existing);
  }

  return [...projectMap.values()]
    .map((p) => ({
      amount: p.amount,
      color: p.color,
      cost: p.cost,
      members: [...p.members.values()]
        .map((m) => ({ amount: m.amount, cost: m.cost, name: m.name, profit: m.amount - m.cost }))
        .sort((a, b) => b.amount - a.amount),
      name: p.name,
      profit: p.amount - p.cost,
    }))
    .sort((a, b) => b.amount - a.amount);
}

export function buildMemberRows(report: SavedWeeklyReportData | undefined): ProfitRow[] {
  if (!report?.report?.length) return [];

  const memberMap = new Map<
    string,
    { amount: number; color: string; cost: number; name: string }
  >();

  for (const row of report.report) {
    const name = row.user_name?.trim() || `User ${row.user_id ?? 0}`;
    const existing = memberMap.get(name) ?? {
      amount: 0,
      color: "var(--track-chart-series-cost)",
      cost: 0,
      name,
    };
    const billableCents = (row.billable_amounts_in_cents ?? []).reduce((s, v) => s + v, 0);
    existing.amount += billableCents / 100;
    memberMap.set(name, existing);
  }

  return [...memberMap.values()]
    .map((m) => ({
      amount: m.amount,
      color: m.color,
      cost: m.cost,
      members: [],
      name: m.name,
      profit: m.amount - m.cost,
    }))
    .sort((a, b) => b.amount - a.amount);
}

export function buildDayAmounts(report: SavedWeeklyReportData | undefined): DayAmounts[] {
  if (!report?.report?.length) return [];

  const dayTotals = new Map<number, { amount: number; cost: number }>();
  let maxDayIndex = 0;

  for (const row of report.report) {
    const amounts = row.billable_amounts_in_cents ?? [];
    for (let i = 0; i < amounts.length; i++) {
      const existing = dayTotals.get(i) ?? { amount: 0, cost: 0 };
      existing.amount += amounts[i] / 100;
      dayTotals.set(i, existing);
      if (i > maxDayIndex) maxDayIndex = i;
    }
  }

  const result: DayAmounts[] = [];
  for (let i = 0; i <= maxDayIndex; i++) {
    const day = dayTotals.get(i) ?? { amount: 0, cost: 0 };
    result.push({
      amount: day.amount,
      cost: day.cost,
      label: `Day ${i + 1}`,
      profit: day.amount - day.cost,
    });
  }
  return result;
}
