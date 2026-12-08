import { AppButton, AppInlineNotice } from "@opentickly/web-ui";
import { useState } from "react";
import { useTranslation } from "react-i18next";

import type { TwoFactorChallenge, TwoFactorMethod } from "../../shared/api/web/index.ts";
import { WebApiError } from "../../shared/api/web-client.ts";
import { useLoginTwoFactorMutation } from "../../shared/query/web-shell.ts";

export function LoginTwoFactorForm({
  challenge,
  onBack,
  onExpired,
  onSuccess,
}: {
  challenge: TwoFactorChallenge;
  onBack: () => void;
  onExpired: () => void;
  onSuccess: () => void;
}) {
  const { t } = useTranslation("auth");
  const [method, setMethod] = useState<TwoFactorMethod>("totp");
  const [error, setError] = useState<string>();
  const verify = useLoginTwoFactorMutation();
  const isTotp = method === "totp";

  return (
    <form
      className="space-y-4"
      data-testid="login-two-factor"
      onSubmit={async (event) => {
        event.preventDefault();
        if (verify.isPending) return;
        const code = new FormData(event.currentTarget).get("code");
        if (typeof code !== "string" || !code.trim()) return;
        setError(undefined);
        try {
          await verify.mutateAsync({ challenge_token: challenge.challenge_token, method, code });
          onSuccess();
        } catch (failure) {
          const key = failure instanceof WebApiError ? failure.code : undefined;
          if (key === "two_factor_challenge_expired") {
            onExpired();
            return;
          }
          setError(
            key === "invalid_two_factor_code" ? "twoFactor.invalid" : "couldNotCompleteRequest",
          );
        }
      }}
    >
      <h2 className="text-base font-semibold">{t("twoFactor.title")}</h2>
      <p className="text-sm text-[var(--track-text-muted)]">
        {t(isTotp ? "twoFactor.totpHelp" : "twoFactor.recoveryHelp")}
      </p>
      <label className="flex flex-col gap-2 text-sm font-medium">
        {t(isTotp ? "twoFactor.totpCode" : "twoFactor.recoveryCode")}
        <input
          key={method}
          autoComplete={isTotp ? "one-time-code" : "off"}
          className="h-10 rounded-md border border-[var(--track-border)] bg-[var(--track-surface)] px-3 text-base"
          disabled={verify.isPending}
          inputMode={isTotp ? "numeric" : "text"}
          maxLength={isTotp ? 6 : undefined}
          name="code"
          pattern={isTotp ? "[0-9]{6}" : undefined}
          required
        />
      </label>
      {error && <AppInlineNotice tone="error">{t(error)}</AppInlineNotice>}
      <AppButton className="w-full" disabled={verify.isPending} type="submit">
        {t(verify.isPending ? "submitting" : "twoFactor.verify")}
      </AppButton>
      <div className="flex flex-wrap justify-between gap-2">
        {challenge.methods.includes(isTotp ? "recovery_code" : "totp") && (
          <button
            className="text-sm text-[var(--track-accent-text)] hover:underline"
            disabled={verify.isPending}
            type="button"
            onClick={() => {
              setMethod(isTotp ? "recovery_code" : "totp");
              setError(undefined);
            }}
          >
            {t(isTotp ? "twoFactor.useRecovery" : "twoFactor.useTotp")}
          </button>
        )}
        <button
          className="text-sm text-[var(--track-text-muted)] hover:underline"
          disabled={verify.isPending}
          type="button"
          onClick={onBack}
        >
          {t("twoFactor.back")}
        </button>
      </div>
    </form>
  );
}
