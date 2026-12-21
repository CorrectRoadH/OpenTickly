import { AppInlineNotice } from "@opentickly/web-ui";
import { type ReactElement, useEffect, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

import type { LoginRequestDto, RegisterRequestDto } from "../../shared/api/web-contract.ts";
import type {
  RegistrationPendingVerification,
  TwoFactorChallenge,
} from "../../shared/api/web/index.ts";
import { WebApiError } from "../../shared/api/web-client.ts";
import { isWebAuthnCancelledError, isWebAuthnSupported } from "../../shared/lib/webauthn.ts";
import { resolveHomePath } from "../../shared/lib/workspace-routing.ts";
import {
  useLoginMutation,
  usePasskeyLoginMutation,
  useRegisterMutation,
  useSsoProvidersQuery,
} from "../../shared/query/web-shell.ts";
import { LoginTwoFactorForm } from "./LoginTwoFactorForm.tsx";
import { AuthForm, type OidcProviderButton } from "./AuthForm.tsx";

const ssoErrorMessageKeys: Record<string, string> = {
  account_exists: "ssoAccountExists",
  verification_required: "ssoVerificationRequired",
  account_not_found: "ssoAccountNotFound",
  email_not_allowed: "ssoEmailNotAllowed",
  email_unverified: "ssoEmailUnverified",
  identity_taken: "ssoIdentityTaken",
  link_not_allowed: "ssoLinkNotAllowed",
};

type AuthFeatureProps = {
  mode: "login" | "register";
  /** Sanitized same-site path to open after a successful login. */
  redirectTo?: string;
};

function isVerificationPending(data: unknown): data is RegistrationPendingVerification {
  return (
    data != null &&
    typeof data === "object" &&
    "email_verification_required" in data &&
    (data as RegistrationPendingVerification).email_verification_required === true
  );
}

export function AuthFeature({ mode, redirectTo }: AuthFeatureProps): ReactElement {
  const { t } = useTranslation("auth");
  const navigate = useNavigate();
  const [challenge, setChallenge] = useState<TwoFactorChallenge | null>(null);
  const [expired, setExpired] = useState(false);
  const loginMutation = useLoginMutation();
  const passkeyLoginMutation = usePasskeyLoginMutation();
  const registerMutation = useRegisterMutation();
  const providersQuery = useSsoProvidersQuery();
  const passkeysEnabled =
    mode === "login" && providersQuery.data?.passkeys?.enabled === true && isWebAuthnSupported();
  const oidcProvider: OidcProviderButton | null =
    mode === "login" && providersQuery.data?.oidc.enabled
      ? {
          providerName: providersQuery.data.oidc.provider_name,
          loginPath: providersQuery.data.oidc.login_path,
        }
      : null;

  // The SSO callback redirects back to /login?sso_error=1 when the provider
  // flow fails, so surface a single toast and clean the URL.
  useEffect(() => {
    if (mode !== "login") {
      return;
    }
    const params = new URLSearchParams(window.location.search);
    if (params.get("sso_error") === null) {
      return;
    }
    const code = params.get("sso_error") ?? "";
    toast.error(t(ssoErrorMessageKeys[code] ?? "ssoSignInFailed"));
    params.delete("sso_error");
    const query = params.toString();
    window.history.replaceState(null, "", window.location.pathname + (query ? `?${query}` : ""));
  }, [mode, t]);

  function navigateAfterLogin() {
    if (redirectTo) {
      void navigate({ href: redirectTo });
      return;
    }
    void navigate({ to: resolveHomePath() });
  }

  async function handlePasskeyLogin() {
    setExpired(false);
    try {
      await passkeyLoginMutation.mutateAsync();
      navigateAfterLogin();
    } catch (error) {
      if (isWebAuthnCancelledError(error)) {
        return;
      }
      toast.error(resolveAuthErrorMessage(error, t));
    }
  }

  async function handleSubmit(payload: LoginRequestDto | RegisterRequestDto) {
    try {
      if (mode === "login") {
        setExpired(false);
        const result = await loginMutation.mutateAsync(payload as LoginRequestDto);
        if ("challenge_token" in result) {
          setChallenge(result);
          loginMutation.reset();
          return;
        }
      } else {
        const result = await registerMutation.mutateAsync(payload as RegisterRequestDto);
        if (isVerificationPending(result.data)) {
          void navigate({
            to: "/verify-email",
            search: { email: result.data.email },
          });
          return;
        }
      }

      if (mode === "login") {
        navigateAfterLogin();
        return;
      }
      void navigate({
        to: resolveHomePath(),
      });
    } catch (error) {
      toast.error(resolveAuthErrorMessage(error, t));
    }
  }

  if (mode === "login" && challenge) {
    return (
      <LoginTwoFactorForm
        challenge={challenge}
        onBack={() => setChallenge(null)}
        onExpired={() => {
          setExpired(true);
          setChallenge(null);
        }}
        onSuccess={navigateAfterLogin}
      />
    );
  }

  return (
    <>
      {mode === "login" && expired && (
        <AppInlineNotice className="mb-4" tone="error">
          {t("twoFactor.expired")}
        </AppInlineNotice>
      )}
      <AuthForm
        isPasskeyPending={passkeyLoginMutation.isPending}
        isSubmitting={loginMutation.isPending || registerMutation.isPending}
        mode={mode}
        oidcProvider={oidcProvider}
        onPasskeyLogin={handlePasskeyLogin}
        onSubmit={handleSubmit}
        passkeysEnabled={passkeysEnabled}
        redirectTo={redirectTo}
      />
    </>
  );
}

function resolveAuthErrorMessage(error: unknown, t: (key: string) => string): string {
  if (error instanceof WebApiError) {
    if (typeof error.data === "string" && error.data.length > 0) {
      return error.data;
    }

    if (typeof error.userMessage === "string" && error.userMessage.length > 0) {
      return error.userMessage;
    }

    if (
      typeof error.data === "object" &&
      error.data !== null &&
      "message" in error.data &&
      typeof error.data.message === "string" &&
      error.data.message.length > 0
    ) {
      return error.data.message;
    }
  }

  return t("couldNotCompleteRequest");
}
