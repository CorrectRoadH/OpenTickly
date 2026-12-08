/* @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { ProfileTwoFactor } from "./ProfileTwoFactor.tsx";

const api = vi.hoisted(() => ({
  getWebTwoFactorStatus: vi.fn(),
  setupWebTwoFactor: vi.fn(),
  enableWebTwoFactor: vi.fn(),
  regenerateWebTwoFactorRecoveryCodes: vi.fn(),
}));

vi.mock("../../shared/api/web/index.ts", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../shared/api/web/index.ts")>()),
  ...api,
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

function renderSection() {
  return render(
    <QueryClientProvider
      client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}
    >
      <ProfileTwoFactor onStatusChange={() => undefined} />
    </QueryClientProvider>,
  );
}

describe("ProfileTwoFactor", () => {
  beforeEach(() => vi.resetAllMocks());

  it("explains when two-factor authentication is unavailable", async () => {
    api.getWebTwoFactorStatus.mockResolvedValue({
      data: { available: false, enabled: false, recovery_codes_remaining: 0 },
    });
    renderSection();
    await screen.findByText("twoFactor.unavailable");
    expect(screen.queryByRole("button", { name: "twoFactor.enable" })).toBeNull();
  });

  it("shows enrollment and keeps recovery codes until explicit acknowledgment", async () => {
    api.getWebTwoFactorStatus
      .mockResolvedValueOnce({
        data: { available: true, enabled: false, recovery_codes_remaining: 0 },
      })
      .mockResolvedValue({ data: { available: true, enabled: true, recovery_codes_remaining: 1 } });
    api.setupWebTwoFactor.mockResolvedValue({
      data: { secret: "TESTSECRET", otpauth_uri: "otpauth://totp/Test?secret=TESTSECRET" },
    });
    api.enableWebTwoFactor.mockResolvedValue({ data: { recovery_codes: ["abcde-fghjk"] } });
    renderSection();

    fireEvent.click(await screen.findByRole("button", { name: "twoFactor.enable" }));
    fireEvent.change(screen.getByLabelText("twoFactor.password"), {
      target: { value: "test-fixture" },
    });
    fireEvent.click(screen.getByRole("button", { name: "twoFactor.continue" }));

    await screen.findByText("TESTSECRET");
    fireEvent.change(screen.getByLabelText("twoFactor.code"), { target: { value: "123456" } });
    fireEvent.click(screen.getByRole("button", { name: "twoFactor.confirm" }));

    const codes = await screen.findByTestId("two-factor-recovery");
    expect(within(codes).getByText("abcde-fghjk")).toBeTruthy();
    expect(within(codes).queryByRole("button", { name: "twoFactor.cancel" })).toBeNull();
    fireEvent.click(within(codes).getByRole("button", { name: "twoFactor.saved" }));
    expect(screen.queryByText("abcde-fghjk")).toBeNull();
    await screen.findByRole("button", { name: "twoFactor.disable" });
  });

  it("lets a user retry regeneration after an incorrect password", async () => {
    api.getWebTwoFactorStatus.mockResolvedValue({
      data: { available: true, enabled: true, recovery_codes_remaining: 2 },
    });
    api.regenerateWebTwoFactorRecoveryCodes
      .mockResolvedValueOnce({
        response: new Response(null, { status: 403 }),
        error: { code: "invalid_password", message: "Invalid password" },
      })
      .mockResolvedValueOnce({ data: { recovery_codes: ["12345-67890"] } });
    renderSection();
    fireEvent.click(await screen.findByRole("button", { name: "twoFactor.regenerate" }));
    fireEvent.change(screen.getByLabelText("twoFactor.password"), {
      target: { value: "incorrect" },
    });
    fireEvent.click(screen.getByRole("button", { name: "twoFactor.continue" }));
    await screen.findByText("twoFactor.invalidPassword");

    fireEvent.change(screen.getByLabelText("twoFactor.password"), {
      target: { value: "test-fixture" },
    });
    fireEvent.click(screen.getByRole("button", { name: "twoFactor.continue" }));
    await screen.findByText("12345-67890");
  });
});
