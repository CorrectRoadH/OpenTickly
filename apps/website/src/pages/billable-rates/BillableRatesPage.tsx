import { AppButton, SelectDropdown, SurfaceCard } from "@opentickly/web-ui";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type ReactElement, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

import { DollarIcon, MembersIcon } from "../../shared/ui/icons.tsx";
import type {
  ModelsRate,
  RatesCreationRequest,
} from "../../shared/api/generated/public-track/types.gen.ts";
import { createRate, getRatesByLevel, putWorkspaces } from "../../shared/api/public/track/index.ts";
import { unwrapWebApiResult, WebApiError } from "../../shared/api/web-client.ts";
import { sessionQueryKey, useWorkspaceMembersQuery } from "../../shared/query/web-shell.ts";
import { useSession } from "../../shared/session/session-context.tsx";
import { resolveMemberRateTargets, type MemberRateTarget } from "./member-rate-targets.ts";

const CURRENCIES = [
  "USD",
  "EUR",
  "GBP",
  "CAD",
  "AUD",
  "JPY",
  "CHF",
  "SEK",
  "NOK",
  "DKK",
  "NZD",
  "BRL",
  "INR",
  "PLN",
  "CZK",
  "HUF",
  "RON",
  "BGN",
  "HRK",
  "MXN",
  "ZAR",
  "SGD",
  "HKD",
  "CNY",
  "KRW",
] as const;

type BillingMode = "billable" | "non-billable";

const workspaceRateQueryKey = (workspaceId: number) => ["workspace-rate", workspaceId] as const;

function useWorkspaceRateQuery(workspaceId: number) {
  return useQuery({
    queryFn: () =>
      unwrapWebApiResult(
        getRatesByLevel({
          path: {
            workspace_id: workspaceId,
            level: "workspace",
            level_id: workspaceId,
          },
          query: { type: "billable_rates" },
        }),
      ),
    queryKey: workspaceRateQueryKey(workspaceId),
  });
}

function useUpdateWorkspaceBillingMutation(workspaceId: number) {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (billing: { default_currency: string; default_hourly_rate: number }) =>
      unwrapWebApiResult(
        putWorkspaces({
          path: { workspace_id: workspaceId },
          body: billing,
        }),
      ),
    onSuccess: async () => {
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: workspaceRateQueryKey(workspaceId) }),
        queryClient.invalidateQueries({ queryKey: sessionQueryKey }),
      ]);
    },
  });
}

export function BillableRatesContent(): ReactElement {
  const { t } = useTranslation("billableRates");
  const session = useSession();
  const workspaceId = session.currentWorkspace.id;
  const defaultCurrency = session.currentWorkspace.defaultCurrency ?? "USD";
  const defaultHourlyRate = session.currentWorkspace.defaultHourlyRate ?? 0;

  const rateQuery = useWorkspaceRateQuery(workspaceId);
  const rateMutation = useUpdateWorkspaceBillingMutation(workspaceId);

  const currentRate = findActiveRate(rateQuery.data);

  const [billingMode, setBillingMode] = useState<BillingMode>("billable");
  const [hourlyRate, setHourlyRate] = useState<string>("");
  const [currency, setCurrency] = useState<string>(defaultCurrency);
  const [isDirty, setIsDirty] = useState(false);

  useEffect(() => {
    if (currentRate) {
      setHourlyRate(formatRateAmount(currentRate.amount));
      setBillingMode(currentRate.amount === 0 ? "non-billable" : "billable");
    } else {
      setHourlyRate(formatRateAmount(defaultHourlyRate));
      setBillingMode(defaultHourlyRate > 0 ? "billable" : "non-billable");
    }
    setCurrency(defaultCurrency);
    setIsDirty(false);
  }, [currentRate, defaultHourlyRate, defaultCurrency]);

  const handleSave = () => {
    const amount = billingMode === "non-billable" ? 0 : parseFloat(hourlyRate) || 0;

    rateMutation.mutate(
      {
        default_currency: currency,
        default_hourly_rate: amount,
      },
      {
        onSuccess: () => {
          toast.success(t("toast:workspaceBillableRateUpdated"));
          setIsDirty(false);
        },
        onError: (err) => {
          toast.error(
            err instanceof WebApiError ? err.userMessage : t("toast:failedToSaveWorkspaceRate"),
          );
        },
      },
    );
  };

  return (
    <div className="flex flex-col gap-5" data-testid="billable-rates-section">
      <AboutBillableRatesSection />
      <AboutLaborCostsSection />

      <WorkspaceRateSection
        billingMode={billingMode}
        currency={currency}
        hourlyRate={hourlyRate}
        isSaving={rateMutation.isPending}
        isDirty={isDirty}
        isLoading={rateQuery.isPending}
        onBillingModeChange={(mode) => {
          setBillingMode(mode);
          setIsDirty(true);
        }}
        onCurrencyChange={(c) => {
          setCurrency(c);
          setIsDirty(true);
        }}
        onHourlyRateChange={(val) => {
          setHourlyRate(val);
          setIsDirty(true);
        }}
        onSave={handleSave}
      />

      <WorkspaceMemberRatesSection workspaceId={workspaceId} />
    </div>
  );
}

function AboutBillableRatesSection(): ReactElement {
  const { t } = useTranslation("billableRates");
  return (
    <SurfaceCard>
      <div className="flex gap-3 p-5">
        <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-[var(--track-accent-soft)]">
          <DollarIcon className="h-4 w-4 text-[var(--track-accent)]" />
        </div>
        <div>
          <h2 className="mb-2 text-[14px] font-semibold leading-5 text-[var(--track-text)]">
            {t("aboutBillableRates")}
          </h2>
          <p className="mb-3 text-[12px] leading-5 text-[var(--track-text-soft)]">
            {t("aboutBillableRatesDescription")}
          </p>
          <ol className="list-inside list-decimal space-y-1 text-[12px] leading-5 text-[var(--track-text-soft)]">
            <li>
              <strong className="text-[var(--track-text)]">{t("workspaceRateLevel")}</strong>{" "}
              &mdash; {t("workspaceRateLevelDescription")}
            </li>
            <li>
              <strong className="text-[var(--track-text)]">{t("workspaceMemberRateLevel")}</strong>{" "}
              &mdash;
              {t("workspaceMemberRateLevelDescription")}
            </li>
            <li>
              <strong className="text-[var(--track-text)]">{t("projectRateLevel")}</strong> &mdash;{" "}
              {t("projectRateLevelDescription")}
            </li>
            <li>
              <strong className="text-[var(--track-text)]">{t("projectMemberRateLevel")}</strong>{" "}
              &mdash;
              {t("projectMemberRateLevelDescription")}
            </li>
            <li>
              <strong className="text-[var(--track-text)]">{t("taskSpecificRateLevel")}</strong>{" "}
              &mdash;
              {t("taskSpecificRateLevelDescription")}
            </li>
          </ol>
        </div>
      </div>
    </SurfaceCard>
  );
}

function AboutLaborCostsSection(): ReactElement {
  const { t } = useTranslation("billableRates");
  return (
    <SurfaceCard>
      <div className="flex gap-3 p-5">
        <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-[var(--track-accent-soft)]">
          <MembersIcon className="h-4 w-4 text-[var(--track-accent)]" />
        </div>
        <div>
          <h2 className="mb-2 text-[14px] font-semibold leading-5 text-[var(--track-text)]">
            {t("aboutLaborCosts")}
          </h2>
          <p className="text-[12px] leading-5 text-[var(--track-text-soft)]">
            {t("aboutLaborCostsDescription")}
          </p>
        </div>
      </div>
    </SurfaceCard>
  );
}

type WorkspaceRateSectionProps = {
  billingMode: BillingMode;
  currency: string;
  hourlyRate: string;
  isDirty: boolean;
  isLoading: boolean;
  isSaving: boolean;
  onBillingModeChange: (mode: BillingMode) => void;
  onCurrencyChange: (currency: string) => void;
  onHourlyRateChange: (value: string) => void;
  onSave: () => void;
};

function WorkspaceRateSection(props: WorkspaceRateSectionProps): ReactElement {
  return (
    <SurfaceCard>
      <div className="p-5">
        <h2 className="mb-5 text-[14px] font-semibold leading-5 text-[var(--track-text)]">
          Workspace Rate
        </h2>

        {props.isLoading ? (
          <div className="py-8 text-center text-[12px] text-[var(--track-text-muted)]">
            Loading workspace rate...
          </div>
        ) : (
          <div className="flex flex-col gap-5">
            <BillingModeField onChange={props.onBillingModeChange} value={props.billingMode} />

            {props.billingMode === "billable" ? (
              <div className="flex flex-wrap items-end gap-4">
                <HourlyRateField onChange={props.onHourlyRateChange} value={props.hourlyRate} />
                <CurrencyField onChange={props.onCurrencyChange} value={props.currency} />
              </div>
            ) : null}

            <div>
              <AppButton
                disabled={!props.isDirty || props.isSaving}
                onClick={props.onSave}
                type="button"
              >
                {props.isSaving ? "Saving..." : "Save"}
              </AppButton>
            </div>
          </div>
        )}
      </div>
    </SurfaceCard>
  );
}

function BillingModeField(props: {
  onChange: (mode: BillingMode) => void;
  value: BillingMode;
}): ReactElement {
  return (
    <fieldset>
      <legend className="mb-2 text-[11px] font-semibold uppercase tracking-wider text-[var(--track-text-muted)]">
        Billing
      </legend>
      <div className="flex gap-4">
        <label className="flex cursor-pointer items-center gap-2 text-[12px] text-[var(--track-text)]">
          <input
            checked={props.value === "billable"}
            className="accent-[var(--track-accent)]"
            name="billing-mode"
            onChange={() => props.onChange("billable")}
            type="radio"
          />
          Billable
        </label>
        <label className="flex cursor-pointer items-center gap-2 text-[12px] text-[var(--track-text)]">
          <input
            checked={props.value === "non-billable"}
            className="accent-[var(--track-accent)]"
            name="billing-mode"
            onChange={() => props.onChange("non-billable")}
            type="radio"
          />
          Non-billable
        </label>
      </div>
    </fieldset>
  );
}

function HourlyRateField(props: {
  onChange: (value: string) => void;
  value: string;
}): ReactElement {
  return (
    <div>
      <label
        className="mb-2 block text-[11px] font-semibold uppercase tracking-wider text-[var(--track-text-muted)]"
        htmlFor="hourly-rate-input"
      >
        Hourly Rate
      </label>
      <input
        className="h-9 w-[160px] rounded-[8px] border border-[var(--track-border)] bg-[var(--track-input-bg)] px-3 text-[12px] text-[var(--track-text)] outline-none focus:border-[var(--track-accent)]"
        id="hourly-rate-input"
        inputMode="decimal"
        onChange={(e) => props.onChange(e.target.value)}
        placeholder="0.00"
        type="text"
        value={props.value}
      />
    </div>
  );
}

function CurrencyField(props: {
  onChange: (currency: string) => void;
  value: string;
}): ReactElement {
  return (
    <div>
      <label
        className="mb-2 block text-[11px] font-semibold uppercase tracking-wider text-[var(--track-text-muted)]"
        htmlFor="currency-select"
      >
        Currency
      </label>
      <SelectDropdown
        className="w-[120px]"
        id="currency-select"
        onChange={props.onChange}
        options={CURRENCIES.map((c) => ({ label: c, value: c }))}
        value={props.value}
      />
    </div>
  );
}

function WorkspaceMemberRatesSection({ workspaceId }: { workspaceId: number }): ReactElement {
  const membersQuery = useWorkspaceMembersQuery(workspaceId);
  const members = resolveMemberRateTargets(membersQuery.data?.members);

  return (
    <SurfaceCard>
      <div className="p-5">
        <h2 className="text-[14px] font-semibold leading-5 text-[var(--track-text)]">
          Workspace member rate and labor cost
        </h2>
        <p className="mt-2 text-[12px] leading-5 text-[var(--track-text-soft)]">
          Set individual billable rates and labor costs for each workspace member. Member rates
          override the workspace-level rate.
        </p>
        <div className="mt-4 rounded-[8px] border border-[var(--track-border)]">
          <table className="w-full text-left text-[12px]">
            <thead>
              <tr className="border-b border-[var(--track-border)]">
                <th className="px-4 py-3 text-[11px] font-semibold uppercase tracking-wider text-[var(--track-text-muted)]">
                  Member
                </th>
                <th className="px-4 py-3 text-[11px] font-semibold uppercase tracking-wider text-[var(--track-text-muted)]">
                  Billable Rate
                </th>
                <th className="px-4 py-3 text-[11px] font-semibold uppercase tracking-wider text-[var(--track-text-muted)]">
                  Labor Cost
                </th>
              </tr>
            </thead>
            <tbody>
              {membersQuery.isPending ? (
                <tr>
                  <td className="px-4 py-6 text-center text-[var(--track-text-muted)]" colSpan={3}>
                    Loading members...
                  </td>
                </tr>
              ) : members.length === 0 ? (
                <tr>
                  <td className="px-4 py-6 text-center text-[var(--track-text-muted)]" colSpan={3}>
                    No active workspace members found.
                  </td>
                </tr>
              ) : (
                members.map((member) => (
                  <MemberRateRow key={member.id} member={member} workspaceId={workspaceId} />
                ))
              )}
            </tbody>
          </table>
        </div>
      </div>
    </SurfaceCard>
  );
}

function MemberRateRow({
  member,
  workspaceId,
}: {
  member: MemberRateTarget;
  workspaceId: number;
}): ReactElement {
  const rateQuery = useQuery({
    queryFn: () =>
      unwrapWebApiResult(
        getRatesByLevel({
          path: {
            workspace_id: workspaceId,
            level: "workspace_user",
            level_id: member.id,
          },
          query: { type: "billable_rates" },
        }),
      ),
    queryKey: ["member-rate", workspaceId, member.id],
  });
  const laborQuery = useQuery({
    queryFn: () =>
      unwrapWebApiResult(
        getRatesByLevel({
          path: {
            workspace_id: workspaceId,
            level: "workspace_user",
            level_id: member.id,
          },
          query: { type: "labor_costs" },
        }),
      ),
    queryKey: ["member-labor", workspaceId, member.id],
  });

  const queryClient = useQueryClient();
  const saveMutation = useMutation({
    mutationFn: (request: RatesCreationRequest) =>
      unwrapWebApiResult(
        createRate({
          path: { workspace_id: workspaceId },
          body: request,
        }),
      ),
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: ["member-rate", workspaceId, member.id],
      });
      await queryClient.invalidateQueries({
        queryKey: ["member-labor", workspaceId, member.id],
      });
    },
    onError: (error) => {
      toast.error(
        error instanceof WebApiError
          ? error.userMessage
          : "Could not save the member rate or labor cost.",
      );
    },
  });

  const activeRate = findActiveRate(rateQuery.data as ModelsRate[] | undefined);
  const activeLabor = findActiveRate(laborQuery.data as ModelsRate[] | undefined);

  const [rateValue, setRateValue] = useState("");
  const [laborValue, setLaborValue] = useState("");
  const [dirty, setDirty] = useState(false);

  useEffect(() => {
    setRateValue(formatRateAmount(activeRate?.amount));
    setLaborValue(formatRateAmount(activeLabor?.amount));
    setDirty(false);
  }, [activeRate?.amount, activeLabor?.amount]);

  function handleSave() {
    const rateAmount = parseFloat(rateValue) || 0;
    const laborAmount = parseFloat(laborValue) || 0;

    if (rateAmount > 0) {
      saveMutation.mutate(
        {
          level: "workspace_user",
          level_id: member.id,
          amount: rateAmount,
          mode: "override-all",
          type: "billable_rates",
        },
        {
          onSuccess: () => {
            if (laborAmount > 0) {
              saveMutation.mutate({
                level: "workspace_user",
                level_id: member.id,
                amount: laborAmount,
                mode: "override-all",
                type: "labor_costs",
              });
            }
            setDirty(false);
          },
        },
      );
      return;
    }

    if (laborAmount > 0) {
      saveMutation.mutate(
        {
          level: "workspace_user",
          level_id: member.id,
          amount: laborAmount,
          mode: "override-all",
          type: "labor_costs",
        },
        {
          onSuccess: () => {
            setDirty(false);
          },
        },
      );
    }
  }

  return (
    <tr className="border-b border-[var(--track-border)] last:border-b-0">
      <td className="px-4 py-3">
        <div className="flex items-center gap-2">
          <div className="flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-[var(--track-accent-soft)] text-[11px] font-semibold text-[var(--track-accent)]">
            {member.name.charAt(0).toUpperCase()}
          </div>
          <div className="min-w-0">
            <div className="truncate text-[12px] text-[var(--track-text)]">{member.name}</div>
            {member.email ? (
              <div className="truncate text-[11px] text-[var(--track-text-muted)]">
                {member.email}
              </div>
            ) : null}
          </div>
        </div>
      </td>
      <td className="px-4 py-3">
        <div className="flex items-center gap-1">
          <input
            className="h-8 w-[100px] rounded-[6px] border border-[var(--track-border)] bg-[var(--track-input-bg)] px-2 text-[12px] text-[var(--track-text)] outline-none focus:border-[var(--track-accent)]"
            inputMode="decimal"
            onChange={(e) => {
              setRateValue(e.target.value);
              setDirty(true);
            }}
            placeholder="0.00"
            type="text"
            value={rateQuery.isPending ? "..." : rateValue}
          />
          {dirty ? (
            <AppButton
              disabled={saveMutation.isPending}
              onClick={handleSave}
              size="sm"
              type="button"
            >
              Save
            </AppButton>
          ) : null}
        </div>
      </td>
      <td className="px-4 py-3">
        <input
          className="h-8 w-[100px] rounded-[6px] border border-[var(--track-border)] bg-[var(--track-input-bg)] px-2 text-[12px] text-[var(--track-text)] outline-none focus:border-[var(--track-accent)]"
          inputMode="decimal"
          onChange={(e) => {
            setLaborValue(e.target.value);
            setDirty(true);
          }}
          placeholder="0.00"
          type="text"
          value={laborQuery.isPending ? "..." : laborValue}
        />
      </td>
    </tr>
  );
}

/**
 * Find the active (non-deleted) rate from the API response array.
 * The API returns rates sorted by start date; the active one has no deleted_at.
 */
function findActiveRate(rates: Array<ModelsRate> | undefined): ModelsRate | undefined {
  const now = Date.now();
  return rates?.find(
    (rate) =>
      !rate.deleted_at &&
      (!rate.start || Date.parse(rate.start) <= now) &&
      (!rate.end || Date.parse(rate.end) > now),
  );
}

/**
 * Format rate amount in currency units to a 2-decimal display value.
 */
function formatRateAmount(amount: number | undefined): string {
  if (amount === undefined || amount === 0) return "0.00";
  return amount.toFixed(2);
}
