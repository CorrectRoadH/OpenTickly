import {
  AppButton,
  AppInlineNotice,
  Dialog,
  DialogBody,
  DialogFooter,
  DialogHeader,
  SurfaceCard,
} from "@opentickly/web-ui";
import { type ReactElement, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

import {
  type OAuthGrant,
  useOAuthGrantsQuery,
  useRevokeOAuthGrantMutation,
} from "../../shared/query/web-shell-oauth.ts";
import { oauthScopeLabelKeys, sortOAuthScopes } from "../oauth/oauth-scopes.ts";

/*
 * Profile → Connected apps (docs/mcp/oauth.md → "Account UI"): the user's
 * active MCP OAuth grants, each revocable after confirmation.
 */
export function ProfileConnectedApps(): ReactElement {
  const { t } = useTranslation("profile");
  const grants = useOAuthGrantsQuery();
  const [confirming, setConfirming] = useState<OAuthGrant | null>(null);

  return (
    <SurfaceCard>
      <section className="space-y-3 p-5" data-testid="profile-connected-apps" id="connected-apps">
        <h3 className="text-[14px] font-semibold">{t("connectedApps.title")}</h3>
        <p className="text-[12px] text-[var(--track-text-muted)]">
          {t("connectedApps.description")}
        </p>
        {grants.isPending ? (
          <p className="text-[13px] text-[var(--track-text-muted)]">{t("connectedApps.loading")}</p>
        ) : grants.isError ? (
          <AppInlineNotice tone="error">{t("connectedApps.loadFailed")}</AppInlineNotice>
        ) : grants.data.length === 0 ? (
          <p
            className="rounded-[8px] border border-dashed border-[var(--track-border)] p-4 text-[13px] text-[var(--track-text-muted)]"
            data-testid="connected-apps-empty"
          >
            {t("connectedApps.empty")}
          </p>
        ) : (
          <ul className="divide-y divide-[var(--track-border)] border-t border-[var(--track-border)]">
            {grants.data.map((grant) => (
              <ConnectedAppRow grant={grant} key={grant.id} onRevoke={() => setConfirming(grant)} />
            ))}
          </ul>
        )}
      </section>
      {confirming ? (
        <RevokeGrantDialog grant={confirming} onClose={() => setConfirming(null)} />
      ) : null}
    </SurfaceCard>
  );
}

function ConnectedAppRow({
  grant,
  onRevoke,
}: {
  grant: OAuthGrant;
  onRevoke: () => void;
}): ReactElement {
  const { i18n, t } = useTranslation("profile");
  const format = (value: string) => formatDateTime(value, i18n.language);

  return (
    <li
      className="flex flex-col gap-3 py-3 sm:flex-row sm:items-center sm:justify-between"
      data-testid="connected-app"
    >
      <div className="min-w-0 space-y-1">
        <p className="text-[14px] font-semibold text-[var(--track-text)]">
          {grant.client_name}
          <span
            className={`ml-2 break-all text-[12px] font-normal ${
              grant.client_host
                ? "text-[var(--track-text-muted)]"
                : "text-[var(--track-warning-text)]"
            }`}
          >
            {grant.client_host ?? t("connectedApps.unverified")}
          </span>
        </p>
        <p className="text-[12px] text-[var(--track-text-muted)]">
          {t("connectedApps.scopes")}:{" "}
          {sortOAuthScopes(grant.scopes)
            .map((scope) => {
              const key = oauthScopeLabelKeys[scope];
              return key ? t(`connectedApps.${key}`) : scope;
            })
            .join(", ")}
        </p>
        <p className="text-[12px] text-[var(--track-text-muted)]">
          {t("connectedApps.createdAt", { date: format(grant.created_at) })}
          {" · "}
          {grant.last_used_at
            ? t("connectedApps.lastUsedAt", { date: format(grant.last_used_at) })
            : t("connectedApps.neverUsed")}
        </p>
      </div>
      <AppButton danger onClick={onRevoke} size="sm" type="button">
        {t("connectedApps.revoke")}
      </AppButton>
    </li>
  );
}

function RevokeGrantDialog({
  grant,
  onClose,
}: {
  grant: OAuthGrant;
  onClose: () => void;
}): ReactElement {
  const { t } = useTranslation("profile");
  const revoke = useRevokeOAuthGrantMutation();

  async function confirm(): Promise<void> {
    try {
      await revoke.mutateAsync(grant.id);
      toast.success(t("connectedApps.revoked", { client: grant.client_name }));
      onClose();
    } catch {
      toast.error(t("connectedApps.revokeFailed"));
    }
  }

  return (
    <Dialog onClose={onClose} testId="revoke-connected-app-dialog">
      <DialogHeader
        onClose={onClose}
        title={t("connectedApps.revokeConfirmTitle", { client: grant.client_name })}
      />
      <DialogBody>
        <p className="text-[13px] leading-5 text-[var(--track-text-muted)]">
          {grant.client_host
            ? t("connectedApps.revokeConfirmBody", {
                client: grant.client_name,
                host: grant.client_host,
              })
            : t("connectedApps.revokeConfirmBodyUnverified", { client: grant.client_name })}
        </p>
        {revoke.isError ? (
          <AppInlineNotice className="mt-3" tone="error">
            {t("connectedApps.revokeFailed")}
          </AppInlineNotice>
        ) : null}
      </DialogBody>
      <DialogFooter>
        <AppButton onClick={onClose} type="button" variant="secondary">
          {t("connectedApps.cancel")}
        </AppButton>
        <AppButton danger disabled={revoke.isPending} onClick={() => void confirm()} type="button">
          {t("connectedApps.revokeConfirm")}
        </AppButton>
      </DialogFooter>
    </Dialog>
  );
}

function formatDateTime(value: string, language: string): string {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return new Intl.DateTimeFormat(language, { dateStyle: "medium", timeStyle: "short" }).format(
    date,
  );
}
