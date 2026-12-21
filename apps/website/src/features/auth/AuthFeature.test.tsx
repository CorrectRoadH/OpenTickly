/* @vitest-environment jsdom */
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { ComponentProps } from "react";
import { describe, expect, it, vi, beforeEach } from "vite-plus/test";

import { WebApiError } from "../../shared/api/web-client.ts";
import { AuthFeature } from "./AuthFeature.tsx";

const mockNavigate = vi.fn();
const mockLoginMutation = vi.fn();
const mockPasskeyLoginMutation = vi.fn();
const mockTwoFactorMutation = vi.fn();
const mockRegisterMutation = vi.fn();
const mockToastError = vi.fn();

vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: (key: string) => key,
  }),
  initReactI18next: { type: "3rdParty", init: () => undefined },
}));

vi.mock("@tanstack/react-router", () => ({
  Link: ({ children, search, ...props }: ComponentProps<"a"> & { search?: unknown }) => (
    <a data-search={search === undefined ? undefined : JSON.stringify(search)} {...props}>
      {children}
    </a>
  ),
  useNavigate: () => mockNavigate,
}));

vi.mock("sonner", () => ({
  toast: {
    error: (...args: unknown[]) => mockToastError(...args),
  },
}));

const mockSsoProvidersQuery = vi.fn();

vi.mock("../../shared/query/web-shell.ts", () => ({
  useLoginMutation: () => mockLoginMutation(),
  useLoginTwoFactorMutation: () => mockTwoFactorMutation(),
  usePasskeyLoginMutation: () => mockPasskeyLoginMutation(),
  useRegisterMutation: () => mockRegisterMutation(),
  useSsoProvidersQuery: () => mockSsoProvidersQuery(),
}));

describe("AuthFeature", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockLoginMutation.mockReturnValue({
      isPending: false,
      mutateAsync: vi
        .fn()
        .mockRejectedValue(new WebApiError("Request failed", 404, "User does not exist.")),
    });
    mockPasskeyLoginMutation.mockReturnValue({
      isPending: false,
      mutateAsync: vi.fn(),
    });
    mockRegisterMutation.mockReturnValue({
      isPending: false,
      mutateAsync: vi.fn(),
    });
    mockSsoProvidersQuery.mockReturnValue({ data: undefined });
  });

  it("offers the instance OpenID Connect provider when it is enabled", () => {
    mockSsoProvidersQuery.mockReturnValue({
      data: { oidc: { enabled: true, provider_name: "Google", login_path: "/auth/oidc/login" } },
    });

    render(<AuthFeature mode="login" />);

    expect(screen.getByTestId("oidc-login-button")).toHaveTextContent("ssoContinueWith");
  });

  it("hides the OpenID Connect button when the provider is disabled", () => {
    mockSsoProvidersQuery.mockReturnValue({
      data: { oidc: { enabled: false, provider_name: "", login_path: "/auth/oidc/login" } },
    });

    render(<AuthFeature mode="login" />);

    expect(screen.queryByTestId("oidc-login-button")).not.toBeInTheDocument();
  });

  it("offers passkey sign-in when passkeys are enabled and WebAuthn is supported", async () => {
    const mutateAsync = vi.fn().mockResolvedValue({ user: { id: 1 } });
    mockPasskeyLoginMutation.mockReturnValue({ isPending: false, mutateAsync });
    mockSsoProvidersQuery.mockReturnValue({
      data: {
        oidc: { enabled: false, provider_name: "", login_path: "/auth/oidc/login" },
        passkeys: { enabled: true },
      },
    });
    Object.defineProperty(window, "PublicKeyCredential", {
      configurable: true,
      value: function PublicKeyCredential() {},
    });
    Object.defineProperty(navigator, "credentials", {
      configurable: true,
      value: { create: vi.fn(), get: vi.fn() },
    });

    render(<AuthFeature mode="login" redirectTo="/timer" />);

    const button = screen.getByTestId("passkey-login-button");
    expect(button).toHaveTextContent("passkey.signInButton");
    fireEvent.click(button);

    await waitFor(() => {
      expect(mutateAsync).toHaveBeenCalledTimes(1);
      expect(mockNavigate).toHaveBeenCalledWith({ href: "/timer" });
    });
  });

  it("shows login errors in a toast instead of an inline alert", async () => {
    render(<AuthFeature mode="login" />);

    fireEvent.change(screen.getByLabelText("emailOrUsername"), {
      target: { value: "missing@example.com" },
    });
    fireEvent.change(screen.getByLabelText("password"), {
      target: { value: "secret1" },
    });
    fireEvent.click(screen.getByRole("button", { name: "logIn" }));

    await waitFor(() => {
      expect(mockToastError).toHaveBeenCalledWith("User does not exist.");
    });
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it.each(["", "   "])(
    "shows a validation toast for a blank login identifier %j",
    async (email) => {
      const mutateAsync = vi.fn();
      mockLoginMutation.mockReturnValue({ isPending: false, mutateAsync });
      render(<AuthFeature mode="login" />);

      fireEvent.change(screen.getByLabelText("emailOrUsername"), { target: { value: email } });
      fireEvent.change(screen.getByLabelText("password"), { target: { value: "test-fixture" } });
      fireEvent.click(screen.getByRole("button", { name: "logIn" }));

      await waitFor(() => expect(mockToastError).toHaveBeenCalledWith("loginValidation"));
      expect(mutateAsync).not.toHaveBeenCalled();
    },
  );

  it("shows a validation toast for an incomplete registration", async () => {
    const mutateAsync = vi.fn();
    mockRegisterMutation.mockReturnValue({ isPending: false, mutateAsync });
    render(<AuthFeature mode="register" />);

    fireEvent.click(screen.getByRole("button", { name: "register" }));

    await waitFor(() => expect(mockToastError).toHaveBeenCalledWith("registerValidation"));
    expect(mutateAsync).not.toHaveBeenCalled();
  });

  it("returns to password login when the recovery-code challenge expires", async () => {
    mockLoginMutation.mockReturnValue({
      isPending: false,
      reset: vi.fn(),
      mutateAsync: vi.fn().mockResolvedValue({
        challenge_token: "challenge",
        expires_at: "2099-01-01T00:00:00Z",
        methods: ["totp", "recovery_code"],
      }),
    });
    const verify = vi
      .fn()
      .mockRejectedValue(
        new WebApiError("Request failed", 401, { code: "two_factor_challenge_expired" }),
      );
    mockTwoFactorMutation.mockReturnValue({ isPending: false, mutateAsync: verify });
    render(<AuthFeature mode="login" />);
    fireEvent.change(screen.getByLabelText("emailOrUsername"), {
      target: { value: "user@example.com" },
    });
    fireEvent.change(screen.getByLabelText("password"), { target: { value: "test-fixture" } });
    fireEvent.click(screen.getByRole("button", { name: "logIn" }));

    expect((await screen.findByLabelText("twoFactor.totpCode")).getAttribute("autocomplete")).toBe(
      "one-time-code",
    );
    expect(mockNavigate).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "twoFactor.useRecovery" }));
    fireEvent.change(screen.getByLabelText("twoFactor.recoveryCode"), {
      target: { value: "abcde-fghjk" },
    });
    fireEvent.click(screen.getByRole("button", { name: "twoFactor.verify" }));

    await screen.findByText("twoFactor.expired");
    expect(screen.getByLabelText("password")).toBeTruthy();
    expect(verify).toHaveBeenCalledWith({
      challenge_token: "challenge",
      method: "recovery_code",
      code: "abcde-fghjk",
    });
  });

  it("links to the SSO login screen on login", () => {
    render(<AuthFeature mode="login" />);

    const link = screen.getByText("ssoButton");
    expect(link.getAttribute("to")).toBe("/login/sso");
  });

  it("returns to the requested page after password login", async () => {
    mockLoginMutation.mockReturnValue({
      isPending: false,
      mutateAsync: vi.fn().mockResolvedValue({ data: {} }),
    });
    render(<AuthFeature mode="login" redirectTo="/oauth/consent?request=req-1" />);
    fireEvent.change(screen.getByLabelText("emailOrUsername"), {
      target: { value: "user@example.com" },
    });
    fireEvent.change(screen.getByLabelText("password"), { target: { value: "test-fixture" } });
    fireEvent.click(screen.getByRole("button", { name: "logIn" }));

    await waitFor(() =>
      expect(mockNavigate).toHaveBeenCalledWith({ href: "/oauth/consent?request=req-1" }),
    );
  });

  it("returns to the requested page after the two-factor step", async () => {
    mockLoginMutation.mockReturnValue({
      isPending: false,
      reset: vi.fn(),
      mutateAsync: vi.fn().mockResolvedValue({
        challenge_token: "challenge",
        expires_at: "2099-01-01T00:00:00Z",
        methods: ["totp"],
      }),
    });
    mockTwoFactorMutation.mockReturnValue({
      isPending: false,
      mutateAsync: vi.fn().mockResolvedValue({}),
    });
    render(<AuthFeature mode="login" redirectTo="/oauth/consent?request=req-1" />);
    fireEvent.change(screen.getByLabelText("emailOrUsername"), {
      target: { value: "user@example.com" },
    });
    fireEvent.change(screen.getByLabelText("password"), { target: { value: "test-fixture" } });
    fireEvent.click(screen.getByRole("button", { name: "logIn" }));
    fireEvent.change(await screen.findByLabelText("twoFactor.totpCode"), {
      target: { value: "123456" },
    });
    fireEvent.click(screen.getByRole("button", { name: "twoFactor.verify" }));

    await waitFor(() =>
      expect(mockNavigate).toHaveBeenCalledWith({ href: "/oauth/consent?request=req-1" }),
    );
  });

  it("carries the return path into the SSO login link", () => {
    render(<AuthFeature mode="login" redirectTo="/oauth/consent?request=req-1" />);

    const link = screen.getByText("ssoButton");
    expect(JSON.parse(link.getAttribute("data-search") ?? "null")).toEqual({
      redirect: "/oauth/consent?request=req-1",
    });
  });

  it("does not show the SSO link on register", () => {
    render(<AuthFeature mode="register" />);

    expect(screen.queryByText("ssoButton")).toBeNull();
  });
});
