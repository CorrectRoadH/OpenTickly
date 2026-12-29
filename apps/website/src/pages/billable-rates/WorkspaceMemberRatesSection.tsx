import { AppButton, SurfaceCard } from "@opentickly/web-ui";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type ReactElement, useEffect, useState } from "react";
import { toast } from "sonner";
import type {
  ModelsRate,
  RatesCreationRequest,
} from "../../shared/api/generated/public-track/types.gen.ts";
import { createRate, getRatesByLevel } from "../../shared/api/public/track/index.ts";
import { unwrapWebApiResult, WebApiError } from "../../shared/api/web-client.ts";
import { useWorkspaceMembersQuery } from "../../shared/query/web-shell.ts";
import { resolveMemberRateTargets, type MemberRateTarget } from "./member-rate-targets.ts";
import { findActiveRate, formatRateAmount } from "./rate-values.ts";

export function WorkspaceMemberRatesSection({
  workspaceId,
}: {
  workspaceId: number;
}): ReactElement {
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
