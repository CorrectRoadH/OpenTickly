import { AppButton, AppInlineNotice, SurfaceCard } from "@opentickly/web-ui";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { useTranslation } from "react-i18next";

import { getWebTwoFactorStatus } from "../../shared/api/web/index.ts";
import { unwrapWebApiResult } from "../../shared/api/web-client.ts";
import { TwoFactorSettingsFlow, type TwoFactorAction } from "./TwoFactorSettingsFlow.tsx";

export function ProfileTwoFactor({ onStatusChange }: { onStatusChange: () => void }) {
  const { t } = useTranslation("profile");
  const [action, setAction] = useState<TwoFactorAction | null>(null);
  const status = useQuery({
    queryKey: ["web-two-factor-status"],
    queryFn: () => unwrapWebApiResult(getWebTwoFactorStatus()),
  });

  return (
    <SurfaceCard>
      <section className="space-y-3 p-5" data-testid="profile-two-factor">
        <h3 className="text-sm font-semibold">{t("twoFactor.title")}</h3>
        <p className="text-xs text-[var(--track-text-muted)]">{t("twoFactor.description")}</p>
        {status.isPending && <p role="status">{t("twoFactor.loading")}</p>}
        {status.isError && (
          <AppInlineNotice tone="error">{t("twoFactor.loadFailed")}</AppInlineNotice>
        )}
        {status.data && (
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm">
            <p className="font-medium">{t(status.data.enabled ? "enabled" : "notEnabled")}</p>
            {status.data.enabled && (
              <p className="text-[var(--track-text-muted)]">
                {t("twoFactor.remaining", { count: status.data.recovery_codes_remaining })}
              </p>
            )}
          </div>
        )}
        {status.data && !status.data.available && (
          <p className="rounded-md bg-[var(--track-surface-muted)] p-3 text-sm">
            {t("twoFactor.unavailable")}
          </p>
        )}
        {action ? (
          <TwoFactorSettingsFlow
            key={action}
            action={action}
            onClose={() => setAction(null)}
            onStatusChange={() => {
              void status.refetch();
              onStatusChange();
            }}
          />
        ) : status.data?.available ? (
          <div className="flex flex-wrap gap-2">
            {status.data.enabled ? (
              <>
                <AppButton type="button" onClick={() => setAction("regenerate")}>
                  {t("twoFactor.regenerate")}
                </AppButton>
                <AppButton variant="secondary" type="button" onClick={() => setAction("disable")}>
                  {t("twoFactor.disable")}
                </AppButton>
              </>
            ) : (
              <AppButton type="button" onClick={() => setAction("enable")}>
                {t("twoFactor.enable")}
              </AppButton>
            )}
          </div>
        ) : null}
      </section>
    </SurfaceCard>
  );
}
