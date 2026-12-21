import { Link } from "@tanstack/react-router";
import { type ReactElement } from "react";
import { useForm } from "react-hook-form";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { z } from "zod";

import type { LoginRequestDto, RegisterRequestDto } from "../../shared/api/web-contract.ts";
import { buildLoginRedirectSearch } from "../../shared/lib/return-path.ts";

const loginSchema = z.object({
  email: z.string().trim().min(1),
  password: z.string().min(1),
});

const registerSchema = z.object({
  email: z.string().email(),
  password: z.string().min(1),
  fullName: z.string().optional(),
});

type AuthMode = "login" | "register";

export type OidcProviderButton = {
  providerName: string;
  loginPath: string;
};

type AuthFormProps = {
  isPasskeyPending?: boolean;
  isSubmitting?: boolean;
  mode: AuthMode;
  oidcProvider?: OidcProviderButton | null;
  onPasskeyLogin?: () => Promise<void> | void;
  onSubmit: (payload: LoginRequestDto | RegisterRequestDto) => Promise<void> | void;
  passkeysEnabled?: boolean;
  /** Same-site path to return to after login; carried into the SSO entry. */
  redirectTo?: string;
};

type LoginFormValues = z.infer<typeof loginSchema>;
type RegisterFormValues = z.infer<typeof registerSchema>;

const fieldClassName =
  "h-9 w-full rounded-[6px] border border-[var(--track-border)] bg-[var(--track-surface)] px-3 text-[14px] text-[var(--track-text)] shadow-[0_1px_0_0_var(--track-depth-border)] outline-none transition-[border-color,box-shadow] duration-[var(--duration-fast)] placeholder:text-[var(--track-text-soft)] focus:border-[var(--track-accent)]";

export function AuthForm({
  isPasskeyPending = false,
  isSubmitting = false,
  mode,
  oidcProvider = null,
  onPasskeyLogin,
  onSubmit,
  passkeysEnabled = false,
  redirectTo,
}: AuthFormProps): ReactElement {
  const { t } = useTranslation("auth");
  const form = useForm<LoginFormValues & RegisterFormValues>({
    defaultValues: {
      email: "",
      fullName: "",
      password: "",
    },
  });

  async function handleSubmit(values: LoginFormValues & RegisterFormValues) {
    if (mode === "register") {
      const result = registerSchema.safeParse(values);
      if (!result.success) {
        toast.error(t("registerValidation"));
        return;
      }
      const parsed = result.data;
      await onSubmit({
        email: parsed.email,
        fullname: parsed.fullName,
        password: parsed.password,
        timezone: resolveBrowserTimezone(),
      });
      return;
    }

    const result = loginSchema.safeParse(values);
    if (!result.success) {
      toast.error(t("loginValidation"));
      return;
    }
    await onSubmit(result.data);
  }

  return (
    <form className="space-y-5" onSubmit={form.handleSubmit(handleSubmit)}>
      {mode === "register" ? (
        <Field label={t("fullName")}>
          <input className={fieldClassName} {...form.register("fullName")} />
        </Field>
      ) : null}

      <Field label={mode === "login" ? t("emailOrUsername") : t("email")}>
        <input
          className={fieldClassName}
          placeholder={mode === "login" ? t("emailOrUsernamePlaceholder") : t("emailPlaceholder")}
          type={mode === "login" ? "text" : "email"}
          {...form.register("email")}
        />
      </Field>

      <Field label={t("password")}>
        <input
          className={fieldClassName}
          placeholder={t("passwordPlaceholder")}
          type="password"
          {...form.register("password")}
        />
      </Field>

      {mode === "login" ? (
        <div className="flex justify-end">
          <Link
            className="text-[13px] text-[var(--track-accent-text)] underline-offset-4 hover:underline"
            to="/forgot-password"
          >
            {t("forgotPasswordLink")}
          </Link>
        </div>
      ) : null}

      <button
        className="flex h-10 w-full items-center justify-center rounded-[8px] border-2 border-[var(--track-accent)] bg-[var(--track-accent)] px-3 text-[14px] font-semibold text-[var(--track-button-text)] shadow-[var(--track-depth-accent-shadow)] transition-all duration-[var(--duration-press)] hover:-translate-y-px hover:border-[var(--track-accent-fill-hover)] hover:bg-[var(--track-accent-fill-hover)] hover:shadow-[var(--track-depth-accent-shadow-hover)] active:translate-y-0.5 active:shadow-[var(--track-depth-accent-shadow-active)] disabled:translate-y-0 disabled:cursor-not-allowed disabled:opacity-50 disabled:shadow-none"
        disabled={isSubmitting}
        style={{ transitionTimingFunction: "var(--ease-press)" }}
        type="submit"
      >
        {isSubmitting ? t("submitting") : mode === "login" ? t("logIn") : t("register")}
      </button>

      {mode === "login" ? (
        <>
          <div className="flex items-center gap-3 text-[11px] font-semibold uppercase tracking-[0.15em] text-[var(--track-text-soft)]">
            <span className="h-px flex-1 bg-[var(--track-border)]" />
            {t("orDivider")}
            <span className="h-px flex-1 bg-[var(--track-border)]" />
          </div>
          {passkeysEnabled && onPasskeyLogin ? (
            <button
              className="flex h-10 w-full items-center justify-center rounded-[8px] border border-[var(--track-border)] bg-[var(--track-surface)] px-3 text-[14px] font-semibold text-[var(--track-text)] transition-colors duration-[var(--duration-fast)] hover:border-[var(--track-accent)] hover:bg-[var(--track-surface-hover)] disabled:cursor-not-allowed disabled:opacity-50"
              data-testid="passkey-login-button"
              disabled={isPasskeyPending || isSubmitting}
              onClick={() => {
                void onPasskeyLogin();
              }}
              type="button"
            >
              {isPasskeyPending ? t("submitting") : t("passkey.signInButton")}
            </button>
          ) : null}
          {oidcProvider ? (
            <button
              className="flex h-10 w-full items-center justify-center rounded-[8px] border border-[var(--track-border)] bg-[var(--track-surface)] px-3 text-[14px] font-semibold text-[var(--track-text)] transition-colors duration-[var(--duration-fast)] hover:border-[var(--track-accent)] hover:bg-[var(--track-surface-hover)]"
              data-testid="oidc-login-button"
              onClick={() => window.location.assign(oidcProvider.loginPath)}
              type="button"
            >
              {t("ssoContinueWith", { provider: oidcProvider.providerName })}
            </button>
          ) : null}
          <Link
            className="flex h-10 w-full items-center justify-center rounded-[8px] border border-[var(--track-border)] bg-[var(--track-surface)] px-3 text-[14px] font-semibold text-[var(--track-text)] transition-colors duration-[var(--duration-fast)] hover:border-[var(--track-accent)] hover:bg-[var(--track-surface-hover)]"
            search={buildLoginRedirectSearch(redirectTo)}
            to="/login/sso"
          >
            {t("ssoButton")}
          </Link>
        </>
      ) : null}

      <p className="text-[14px] leading-5 text-[var(--track-text-muted)]">
        {mode === "login" ? t("needAnAccount") : t("alreadyHaveAnAccount")}{" "}
        <Link
          className="font-semibold text-[var(--track-accent-text)] underline-offset-4 hover:underline"
          to={mode === "login" ? "/register" : "/login"}
        >
          {mode === "login" ? t("register") : t("logIn")}
        </Link>
      </p>
    </form>
  );
}

function resolveBrowserTimezone(): string | undefined {
  try {
    const tz = Intl.DateTimeFormat().resolvedOptions().timeZone;
    return typeof tz === "string" && tz.length > 0 ? tz : undefined;
  } catch {
    return undefined;
  }
}

function Field(props: { children: ReactElement; label: string }): ReactElement {
  return (
    <label className="flex flex-col gap-2">
      <span className="text-[11px] font-semibold uppercase text-[var(--track-text-muted)]">
        {props.label}
      </span>
      {props.children}
    </label>
  );
}
