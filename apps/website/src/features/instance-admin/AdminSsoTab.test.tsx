/* @vitest-environment jsdom */
import { fireEvent, render, screen } from "@testing-library/react";
import type React from "react";
import { beforeEach, describe, expect, it, vi } from "vite-plus/test";

import type { InstanceOidcConfig } from "../../shared/api/admin-client.ts";
import { AdminSsoTab } from "./AdminSsoTab.tsx";

const mutate = vi.fn();
let config: InstanceOidcConfig;

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key }),
  initReactI18next: { type: "3rdParty", init: () => undefined },
}));

vi.mock("@opentickly/web-ui", () => ({
  AppSurfaceState: ({ title }: { title: string }) => <p>{title}</p>,
  SurfaceCard: ({ children }: { children: React.ReactNode }) => <section>{children}</section>,
}));

vi.mock("../../shared/query/instance-admin.ts", () => ({
  useInstanceOidcConfigQuery: () => ({ data: config, isPending: false, isError: false }),
  useUpdateInstanceOidcConfigMutation: () => ({ mutate, isPending: false }),
  useTestInstanceOidcConfigMutation: () => ({ mutate: vi.fn(), isPending: false }),
}));

function oidcConfig(overrides: Partial<InstanceOidcConfig>): InstanceOidcConfig {
  return {
    revision: 3,
    enabled: true,
    provider_name: "Google",
    issuer_url: "https://accounts.google.com",
    client_id: "client",
    client_secret_configured: true,
    allowed_email_domains: [],
    auto_provision: false,
    allow_any_email_domain: false,
    redirect_url: "https://track.example.com/auth/oidc/callback",
    login_url: "/auth/oidc/login",
    site_url_configured: true,
    updated_at: "2026-12-09T00:00:00Z",
    ...overrides,
  };
}

const saveButton = () => screen.getByRole("button", { name: "instanceAdmin:save" });
const confirmation = () =>
  screen.queryByRole("checkbox", { name: "instanceAdmin:oidcAnyDomainConfirm" });

describe("AdminSsoTab open provisioning guardrail", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("asks for an explicit confirmation before saving account creation for any email domain", () => {
    config = oidcConfig({});
    render(<AdminSsoTab />);
    expect(confirmation()).toBeNull();

    fireEvent.click(screen.getByRole("switch", { name: "instanceAdmin:oidcAutoProvision" }));

    expect(screen.getByRole("alert").textContent).toContain("instanceAdmin:oidcAnyDomainWarning");
    expect(saveButton()).toHaveProperty("disabled", true);

    fireEvent.click(confirmation() as HTMLElement);
    fireEvent.click(saveButton());

    expect(mutate).toHaveBeenCalledWith(
      expect.objectContaining({
        auto_provision: true,
        allowed_email_domains: [],
        allow_any_email_domain: true,
      }),
      expect.anything(),
    );
  });

  it("needs no confirmation once a domain restricts who can be created", () => {
    config = oidcConfig({ auto_provision: true, allow_any_email_domain: true });
    render(<AdminSsoTab />);
    expect(confirmation()).toHaveProperty("checked", true);

    fireEvent.change(screen.getByPlaceholderText("example.com, example.org"), {
      target: { value: "example.com" },
    });

    expect(confirmation()).toBeNull();
    fireEvent.click(saveButton());
    expect(mutate).toHaveBeenCalledWith(
      expect.objectContaining({
        allowed_email_domains: ["example.com"],
        allow_any_email_domain: false,
      }),
      expect.anything(),
    );
  });
});
