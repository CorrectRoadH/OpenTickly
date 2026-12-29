import { AppButton } from "@opentickly/web-ui";
import { type ReactElement, useState } from "react";
import { toast } from "sonner";
import { useTranslation } from "react-i18next";
import { postCloseAccount } from "../../shared/api/public/track/index.ts";
import { unwrapWebApiResult, WebApiError } from "../../shared/api/web-client.ts";
import { useResetOnboardingMutation } from "../../shared/query/web-shell.ts";
import { PreferenceCard } from "../profile/ProfilePagePrimitives.tsx";
import { AccountField } from "./AccountField.tsx";

export function ChangePasswordSection({
  hasPassword,
  onSave,
}: {
  hasPassword: boolean;
  onSave: (currentPassword: string, newPassword: string) => Promise<void>;
}): ReactElement {
  const { t } = useTranslation("account");
  const [currentPassword, setCurrentPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [saving, setSaving] = useState(false);
  const [open, setOpen] = useState(false);

  const canSubmit =
    currentPassword.length > 0 && newPassword.length >= 6 && newPassword === confirmPassword;

  if (!hasPassword) {
    return (
      <PreferenceCard title={t("passwordActions")}>
        <div className="px-5 py-5">
          <p className="text-[14px] text-[var(--track-text-muted)]">{t("noPasswordSet")}</p>
        </div>
      </PreferenceCard>
    );
  }

  return (
    <PreferenceCard title={t("passwordActions")}>
      <div className="px-5 py-5">
        {!open ? (
          <AppButton type="button" onClick={() => setOpen(true)}>
            {t("changePassword")}
          </AppButton>
        ) : (
          <div className="space-y-4 md:max-w-[300px]">
            <AccountField label={t("currentPassword")}>
              <input
                autoComplete="current-password"
                className="h-[39px] w-full rounded-[8px] border border-[var(--track-border)] bg-[var(--track-surface)] px-[10px] text-[14px] font-medium text-[var(--track-text)] outline-none"
                onChange={(e) => setCurrentPassword(e.target.value)}
                type="password"
                value={currentPassword}
              />
            </AccountField>
            <AccountField label={t("newPassword")}>
              <input
                autoComplete="new-password"
                className="h-[39px] w-full rounded-[8px] border border-[var(--track-border)] bg-[var(--track-surface)] px-[10px] text-[14px] font-medium text-[var(--track-text)] outline-none"
                onChange={(e) => setNewPassword(e.target.value)}
                type="password"
                value={newPassword}
              />
            </AccountField>
            <AccountField label={t("confirmNewPassword")}>
              <input
                autoComplete="new-password"
                className="h-[39px] w-full rounded-[8px] border border-[var(--track-border)] bg-[var(--track-surface)] px-[10px] text-[14px] font-medium text-[var(--track-text)] outline-none"
                onChange={(e) => setConfirmPassword(e.target.value)}
                type="password"
                value={confirmPassword}
              />
            </AccountField>
            {newPassword.length > 0 && newPassword.length < 6 ? (
              <p className="text-[12px] text-red-400">{t("passwordMinLength")}</p>
            ) : null}
            {confirmPassword.length > 0 && newPassword !== confirmPassword ? (
              <p className="text-[12px] text-red-400">{t("passwordsDoNotMatch")}</p>
            ) : null}
            <div className="flex items-center gap-3 pt-2">
              <AppButton
                disabled={!canSubmit || saving}
                type="button"
                onClick={() => {
                  setSaving(true);
                  void onSave(currentPassword, newPassword)
                    .then(() => {
                      setCurrentPassword("");
                      setNewPassword("");
                      setConfirmPassword("");
                      setOpen(false);
                    })
                    .catch((err: unknown) =>
                      toast.error(
                        err instanceof WebApiError ? err.userMessage : t("failedToChangePassword"),
                      ),
                    )
                    .finally(() => setSaving(false));
                }}
              >
                {t("changePassword")}
              </AppButton>
              <AppButton
                type="button"
                onClick={() => {
                  setOpen(false);
                  setCurrentPassword("");
                  setNewPassword("");
                  setConfirmPassword("");
                }}
              >
                {t("cancel")}
              </AppButton>
            </div>
          </div>
        )}
      </div>
    </PreferenceCard>
  );
}

export function ResetOnboardingSection(): ReactElement {
  const { t } = useTranslation("account");
  const resetOnboardingMutation = useResetOnboardingMutation();

  return (
    <PreferenceCard description={t("resetOnboardingDescription")} title={t("resetOnboarding")}>
      <div className="px-5 py-5">
        <AppButton
          disabled={resetOnboardingMutation.isPending}
          type="button"
          onClick={() => {
            resetOnboardingMutation.mutate(undefined, {
              onSuccess: () => {
                toast.success(t("onboardingReset"));
                globalThis.location.reload();
              },
              onError: (err) => {
                toast.error(
                  err instanceof WebApiError ? err.userMessage : t("failedToResetOnboarding"),
                );
              },
            });
          }}
        >
          {t("resetOnboarding")}
        </AppButton>
      </div>
    </PreferenceCard>
  );
}

export function AccountActionsSection({
  organizationName,
}: {
  organizationName: string;
}): ReactElement {
  const { t } = useTranslation("account");
  const [confirming, setConfirming] = useState(false);
  const [closing, setClosing] = useState(false);

  return (
    <PreferenceCard description={t("accountActionsDescription")} title={t("accountActions")}>
      <div className="space-y-4 px-5 py-5">
        <div className="flex items-center justify-between">
          <span className="text-[14px] font-medium text-[var(--track-text)]">
            {t("organization")}
          </span>
          <span className="text-[14px] text-[var(--track-text-muted)]">{organizationName}</span>
        </div>

        <div className="flex items-center justify-between border-t border-[var(--track-border)] pt-4">
          <span className="text-[14px] font-medium text-[var(--track-text)]">
            {t("togglAccount")}
          </span>
          {!confirming ? (
            <AppButton onClick={() => setConfirming(true)} danger type="button">
              {t("closeAccount")}
            </AppButton>
          ) : (
            <div className="flex items-center gap-3">
              <span className="text-[12px] text-red-400">{t("areYouSureCannotUndo")}</span>
              <AppButton
                disabled={closing}
                danger
                type="button"
                onClick={() => {
                  setClosing(true);
                  void unwrapWebApiResult(postCloseAccount())
                    .then(() => {
                      toast.success(t("accountClosed"));
                      globalThis.location.href = "/login";
                    })
                    .catch((err: unknown) => {
                      toast.error(
                        err instanceof WebApiError ? err.userMessage : t("failedToCloseAccount"),
                      );
                      setClosing(false);
                      setConfirming(false);
                    });
                }}
              >
                {t("confirmClose")}
              </AppButton>
              <AppButton type="button" onClick={() => setConfirming(false)}>
                {t("cancel")}
              </AppButton>
            </div>
          )}
        </div>
      </div>
    </PreferenceCard>
  );
}
