import { AppButton } from "@opentickly/web-ui";
import { type ReactElement, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

import type { ModelsProjectUser } from "../../shared/api/generated/public-track/types.gen.ts";
import { WebApiError } from "../../shared/api/web-client.ts";
import { formatCurrencyAmount } from "../../shared/lib/currency.ts";
import {
  type ProjectUserRateChangeMode,
  useUpdateProjectMemberMutation,
} from "../../shared/query/web-shell.ts";

type ProjectTeamMemberRowProps = {
  canEditRates: boolean;
  currency?: string | null;
  displayName: string;
  initials: string;
  member: ModelsProjectUser;
  projectId: number;
  workspaceId: number;
};

export function ProjectTeamMemberRow({
  canEditRates,
  currency,
  displayName,
  initials,
  member,
  projectId,
  workspaceId,
}: ProjectTeamMemberRowProps): ReactElement {
  const { t } = useTranslation("projects");
  const updateMemberMutation = useUpdateProjectMemberMutation(workspaceId);
  const projectUserId = member.id;
  const editable = canEditRates && typeof projectUserId === "number" && projectUserId > 0;

  async function saveRate(
    field: "rate" | "laborCost",
    amount: number,
    mode: ProjectUserRateChangeMode,
  ): Promise<boolean> {
    if (typeof projectUserId !== "number" || projectUserId <= 0) {
      return false;
    }
    try {
      await updateMemberMutation.mutateAsync(
        field === "rate"
          ? {
              projectId,
              projectUserId,
              rate: amount,
              rateChangeMode: mode,
            }
          : {
              laborCost: amount,
              laborCostChangeMode: mode,
              projectId,
              projectUserId,
            },
      );
      toast.success(
        field === "rate"
          ? t("memberRateUpdated", { name: displayName })
          : t("memberCostUpdated", { name: displayName }),
      );
      return true;
    } catch (error) {
      toast.error(error instanceof WebApiError ? error.userMessage : t("memberRateUpdateFailed"));
      return false;
    }
  }

  return (
    <li className="grid grid-cols-[minmax(220px,1.7fr)_150px_150px_160px] items-center border-t border-[var(--track-border)] px-4">
      <div className="flex min-h-[66px] items-center gap-3 pr-3">
        <div className="flex size-7 shrink-0 items-center justify-center rounded-full bg-[var(--track-overlay-border)] text-[11px] font-semibold text-[var(--track-text)]">
          {initials}
        </div>
        <span className="truncate text-[14px] font-medium text-[var(--track-text)]">
          {displayName}
        </span>
      </div>
      <EditableRateCell
        ariaLabel={t("editRateFor", { name: displayName })}
        currency={currency}
        editable={editable}
        isSaving={updateMemberMutation.isPending}
        onSave={(amount, mode) => saveRate("rate", amount, mode)}
        value={member.rate}
      />
      <EditableRateCell
        ariaLabel={t("editCostFor", { name: displayName })}
        currency={currency}
        editable={editable}
        isSaving={updateMemberMutation.isPending}
        onSave={(amount, mode) => saveRate("laborCost", amount, mode)}
        value={member.labor_cost}
      />
      <div className="py-4">
        <p className="text-[14px] font-medium text-[var(--track-text)]">
          {member.manager ? t("manager") : t("member")}
        </p>
        <p className="text-[12px] text-[var(--track-text-muted)]">
          {member.manager ? t("viewsAllEntries") : t("canViewAssignedWork")}
        </p>
      </div>
    </li>
  );
}

function EditableRateCell({
  ariaLabel,
  currency,
  editable,
  isSaving,
  onSave,
  value,
}: {
  ariaLabel: string;
  currency?: string | null;
  editable: boolean;
  isSaving: boolean;
  onSave: (amount: number, mode: ProjectUserRateChangeMode) => Promise<boolean>;
  value: number | null | undefined;
}): ReactElement {
  const { t } = useTranslation("projects");
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState("");
  const [mode, setMode] = useState<ProjectUserRateChangeMode>("override-all");
  const [validationError, setValidationError] = useState<string | null>(null);

  const formatted = value == null ? "-" : formatCurrencyAmount(value, currency);

  if (!editable) {
    return <div className="py-4 text-[14px] text-[var(--track-text-muted)]">{formatted}</div>;
  }

  function startEditing() {
    setDraft(value == null ? "" : value.toFixed(2));
    setMode("override-all");
    setValidationError(null);
    setEditing(true);
  }

  function cancelEditing() {
    setEditing(false);
    setValidationError(null);
  }

  async function submit() {
    const parsed = Number.parseFloat(draft.trim());
    if (!Number.isFinite(parsed) || parsed <= 0) {
      setValidationError(t("rateMustBePositive"));
      return;
    }
    setValidationError(null);
    const saved = await onSave(parsed, mode);
    if (saved) {
      setEditing(false);
    }
  }

  if (!editing) {
    return (
      <div className="py-3 pr-2">
        <button
          aria-label={ariaLabel}
          className="rounded-[6px] border border-transparent px-2 py-1 text-left text-[14px] tabular-nums text-[var(--track-text-muted)] transition hover:border-[var(--track-border)] hover:bg-[var(--track-row-hover)] hover:text-[var(--track-text)]"
          onClick={startEditing}
          type="button"
        >
          {formatted}
        </button>
      </div>
    );
  }

  return (
    <div className="py-2 pr-2">
      <form
        className="flex flex-col gap-1.5"
        onSubmit={(event) => {
          event.preventDefault();
          void submit();
        }}
      >
        <input
          aria-label={ariaLabel}
          autoFocus
          className="h-8 w-[112px] rounded-[6px] border border-[var(--track-accent)] bg-[var(--track-input-bg)] px-2 text-[13px] tabular-nums text-[var(--track-text)] outline-none"
          inputMode="decimal"
          onChange={(event) => {
            setDraft(event.target.value);
            if (validationError) setValidationError(null);
          }}
          onKeyDown={(event) => {
            if (event.key === "Escape") {
              cancelEditing();
            }
          }}
          placeholder="0.00"
          type="text"
          value={draft}
        />
        <select
          aria-label={t("rateChangeMode")}
          className="h-7 w-[132px] rounded-[6px] border border-[var(--track-border)] bg-[var(--track-input-bg)] px-1.5 text-[11px] text-[var(--track-text)] outline-none focus:border-[var(--track-accent)]"
          onChange={(event) => setMode(event.target.value as ProjectUserRateChangeMode)}
          value={mode}
        >
          <option value="override-all">{t("rateChangeOverrideAll")}</option>
          <option value="override-current">{t("rateChangeOverrideCurrent")}</option>
          <option value="start-today">{t("rateChangeStartToday")}</option>
        </select>
        {validationError ? (
          <p className="text-[11px] text-[var(--track-danger-text-strong)]" role="alert">
            {validationError}
          </p>
        ) : null}
        <div className="flex items-center gap-1.5">
          <AppButton disabled={isSaving} size="sm" type="submit">
            {t("save")}
          </AppButton>
          <AppButton
            disabled={isSaving}
            onClick={cancelEditing}
            size="sm"
            type="button"
            variant="secondary"
          >
            {t("cancel")}
          </AppButton>
        </div>
      </form>
    </div>
  );
}
