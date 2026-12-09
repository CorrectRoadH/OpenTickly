import { AppButton, AppInlineNotice } from "@opentickly/web-ui";
import { useMutation } from "@tanstack/react-query";
import { QRCodeSVG } from "qrcode.react";
import { useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";

import {
  disableWebTwoFactor,
  enableWebTwoFactor,
  regenerateWebTwoFactorRecoveryCodes,
  setupWebTwoFactor,
  type TwoFactorRecoveryCodes,
  type TwoFactorSetup,
} from "../../shared/api/web/index.ts";
import { unwrapWebApiResult, WebApiError } from "../../shared/api/web-client.ts";

export type TwoFactorAction = "enable" | "regenerate" | "disable";

type Step =
  | { kind: "password" }
  | { kind: "setup"; setup: TwoFactorSetup }
  | { kind: "recovery"; codes: TwoFactorRecoveryCodes }
  | { kind: "disabled" };

type Submit = { kind: "password"; password: string } | { kind: "setup"; code: string };
const fieldClassName =
  "h-9 w-full max-w-sm rounded-md border border-[var(--track-border)] bg-[var(--track-surface)] px-3 text-sm";

async function submitTwoFactor(action: TwoFactorAction, input: Submit): Promise<Step> {
  if (input.kind === "setup") {
    const codes = await unwrapWebApiResult(enableWebTwoFactor({ body: { code: input.code } }));
    return { kind: "recovery", codes };
  }
  const body = { password: input.password };
  switch (action) {
    case "enable":
      return { kind: "setup", setup: await unwrapWebApiResult(setupWebTwoFactor({ body })) };
    case "regenerate":
      return {
        kind: "recovery",
        codes: await unwrapWebApiResult(regenerateWebTwoFactorRecoveryCodes({ body })),
      };
    case "disable":
      await unwrapWebApiResult(disableWebTwoFactor({ body }));
      return { kind: "disabled" };
  }
}

export function TwoFactorSettingsFlow({
  action,
  onClose,
  onStatusChange,
}: {
  action: TwoFactorAction;
  onClose: () => void;
  onStatusChange: () => void;
}) {
  const { t } = useTranslation("profile");
  const [step, setStep] = useState<Step>({ kind: "password" });
  const submit = useMutation({
    gcTime: 0,
    mutationFn: (input: Submit) => submitTwoFactor(action, input),
    onSuccess: (next) => {
      setStep(next);
      if (next.kind !== "setup") onStatusChange();
      if (next.kind === "disabled") onClose();
    },
    onSettled: (): void => submit.reset(),
  });
  const [error, setError] = useState<unknown>();

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (submit.isPending) return;
    const value = new FormData(event.currentTarget).get("credential");
    if (typeof value !== "string" || !value) return;
    setError(undefined);
    if (step.kind === "setup") {
      void submit.mutateAsync({ kind: "setup", code: value }).catch(setError);
    } else {
      void submit.mutateAsync({ kind: "password", password: value }).catch(setError);
    }
  }

  if (step.kind === "recovery") {
    return <RecoveryCodes codes={step.codes.recovery_codes} onSaved={onClose} />;
  }
  if (step.kind === "disabled") return null;
  const isSetup = step.kind === "setup";
  const errorCode = error instanceof WebApiError ? error.code : undefined;
  const errorKey =
    errorCode === "invalid_password"
      ? "invalidPassword"
      : errorCode === "invalid_two_factor_code"
        ? "invalidCode"
        : "actionFailed";

  return (
    <form
      className="space-y-4 border-t border-[var(--track-border)] pt-4"
      data-testid={isSetup ? "two-factor-setup" : "two-factor-password"}
      key={step.kind}
      onSubmit={handleSubmit}
    >
      {isSetup ? (
        <div className="space-y-3">
          <h4 className="font-semibold">{t("twoFactor.scanTitle")}</h4>
          <p className="text-sm text-[var(--track-text-muted)]">{t("twoFactor.scanHelp")}</p>
          <div className="flex flex-wrap items-start gap-4">
            <QRCodeSVG
              className="shrink-0 rounded-md"
              marginSize={4}
              size={176}
              title={t("twoFactor.qrLabel")}
              value={step.setup.otpauth_uri}
            />
            <div className="min-w-0 space-y-2">
              <p className="text-sm font-medium">{t("twoFactor.secret")}</p>
              <code className="block break-all font-mono text-sm" data-testid="two-factor-secret">
                {step.setup.secret}
              </code>
              <CopyButton label={t("twoFactor.copySecret")} value={step.setup.secret} />
            </div>
          </div>
        </div>
      ) : (
        <>
          <h4 className="font-semibold">{t(`twoFactor.${action}`)}</h4>
          <p className="text-sm text-[var(--track-text-muted)]">{t(`twoFactor.${action}Help`)}</p>
        </>
      )}
      <label className="flex flex-col gap-2 text-sm font-medium">
        {t(isSetup ? "twoFactor.code" : "twoFactor.password")}
        <input
          autoComplete={isSetup ? "one-time-code" : "current-password"}
          className={fieldClassName}
          disabled={submit.isPending}
          inputMode={isSetup ? "numeric" : undefined}
          maxLength={isSetup ? 6 : undefined}
          name="credential"
          pattern={isSetup ? "[0-9]{6}" : undefined}
          required
          type={isSetup ? "text" : "password"}
        />
      </label>
      {error != null && (
        <AppInlineNotice tone="error">{t(`twoFactor.${errorKey}`)}</AppInlineNotice>
      )}
      <div className="flex flex-wrap gap-2">
        <AppButton danger={action === "disable"} disabled={submit.isPending} type="submit">
          {t(
            submit.isPending
              ? "twoFactor.submitting"
              : isSetup
                ? "twoFactor.confirm"
                : "twoFactor.continue",
          )}
        </AppButton>
        <AppButton disabled={submit.isPending} type="button" variant="secondary" onClick={onClose}>
          {t("twoFactor.cancel")}
        </AppButton>
      </div>
    </form>
  );
}

function RecoveryCodes({ codes, onSaved }: { codes: string[]; onSaved: () => void }) {
  const { t } = useTranslation("profile");
  const text = codes.join("\n");

  return (
    <div
      className="space-y-4 border-t border-[var(--track-border)] pt-4"
      data-testid="two-factor-recovery"
    >
      <h4 className="font-semibold">{t("twoFactor.recoveryTitle")}</h4>
      <p className="text-sm text-[var(--track-text-muted)]">{t("twoFactor.recoveryHelp")}</p>
      <ul className="grid w-fit grid-cols-2 gap-x-6 gap-y-2 rounded-md bg-[var(--track-surface-muted)] p-3 font-mono text-sm">
        {codes.map((code) => (
          <li key={code} data-testid="two-factor-recovery-code">
            {code}
          </li>
        ))}
      </ul>
      <div className="flex flex-wrap items-start gap-2">
        <CopyButton label={t("twoFactor.copyCodes")} value={text} />
        <AppButton type="button" variant="secondary" onClick={() => downloadRecoveryCodes(text)}>
          {t("twoFactor.download")}
        </AppButton>
        <AppButton type="button" onClick={onSaved}>
          {t("twoFactor.saved")}
        </AppButton>
      </div>
    </div>
  );
}

function CopyButton({ label, value }: { label: string; value: string }) {
  const { t } = useTranslation("profile");
  const [result, setResult] = useState<"copied" | "copyFailed">();

  return (
    <div className="space-y-1">
      <AppButton
        type="button"
        variant="secondary"
        onClick={async () => {
          try {
            await navigator.clipboard.writeText(value);
            setResult("copied");
          } catch {
            setResult("copyFailed");
          }
        }}
      >
        {label}
      </AppButton>
      {result && (
        <p className="text-xs" role="status">
          {t(`twoFactor.${result}`)}
        </p>
      )}
    </div>
  );
}

function downloadRecoveryCodes(text: string) {
  const url = URL.createObjectURL(new Blob([text], { type: "text/plain;charset=utf-8" }));
  const link = document.createElement("a");
  try {
    link.href = url;
    link.download = "opentickly-recovery-codes.txt";
    document.body.appendChild(link);
    link.click();
  } finally {
    link.remove();
    URL.revokeObjectURL(url);
  }
}
