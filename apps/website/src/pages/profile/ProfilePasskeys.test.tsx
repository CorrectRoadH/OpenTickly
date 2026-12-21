/* @vitest-environment jsdom */

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vite-plus/test";

import "../../app/i18n.ts";
import { ProfilePasskeys } from "./ProfilePasskeys.tsx";

const mockListWebPasskeys = vi.fn();
const mockBeginRegistration = vi.fn();
const mockFinishRegistration = vi.fn();
const mockRenameWebPasskey = vi.fn();
const mockDeleteWebPasskey = vi.fn();
const mockCreatePasskeyCredential = vi.fn();
const mockIsWebAuthnSupported = vi.fn();

vi.mock("../../shared/api/web/index.ts", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../shared/api/web/index.ts")>()),
  beginWebPasskeyRegistration: (...args: unknown[]) => mockBeginRegistration(...args),
  deleteWebPasskey: (...args: unknown[]) => mockDeleteWebPasskey(...args),
  finishWebPasskeyRegistration: (...args: unknown[]) => mockFinishRegistration(...args),
  listWebPasskeys: (...args: unknown[]) => mockListWebPasskeys(...args),
  renameWebPasskey: (...args: unknown[]) => mockRenameWebPasskey(...args),
}));

vi.mock("../../shared/lib/webauthn.ts", () => ({
  createPasskeyCredential: (...args: unknown[]) => mockCreatePasskeyCredential(...args),
  isWebAuthnCancelledError: (error: unknown) =>
    error instanceof Error && (error.name === "NotAllowedError" || error.name === "AbortError"),
  isWebAuthnSupported: () => mockIsWebAuthnSupported(),
}));

function renderPasskeys() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={queryClient}>
      <ProfilePasskeys />
    </QueryClientProvider>,
  );
}

describe("ProfilePasskeys", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockIsWebAuthnSupported.mockReturnValue(true);
    mockListWebPasskeys.mockResolvedValue({
      data: {
        available: true,
        passkeys: [
          {
            backup_eligible: true,
            backup_state: true,
            created_at: "2026-12-20T10:00:00Z",
            id: 42,
            last_used_at: null,
            name: "MacBook Touch ID",
            transports: ["internal"],
          },
        ],
      },
    });
    mockBeginRegistration.mockResolvedValue({
      data: { challenge_token: "tok-1", options: { publicKey: { challenge: "abc" } } },
    });
    mockCreatePasskeyCredential.mockResolvedValue({ id: "cred-1", type: "public-key" });
    mockFinishRegistration.mockResolvedValue({
      data: {
        backup_eligible: true,
        backup_state: true,
        created_at: "2026-12-21T10:00:00Z",
        id: 43,
        last_used_at: null,
        name: "YubiKey",
        transports: ["usb"],
      },
    });
    mockRenameWebPasskey.mockResolvedValue({
      data: {
        backup_eligible: true,
        backup_state: true,
        created_at: "2026-12-20T10:00:00Z",
        id: 42,
        last_used_at: null,
        name: "Work Laptop",
        transports: ["internal"],
      },
    });
    mockDeleteWebPasskey.mockResolvedValue({ data: undefined });
  });

  it("explains when passkeys are unavailable due to missing site URL", async () => {
    mockListWebPasskeys.mockResolvedValue({
      data: { available: false, passkeys: [] },
    });

    renderPasskeys();

    expect(await screen.findByText(/configure an HTTPS Site URL/i)).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Add passkey" })).toBeNull();
  });

  it("registers a new passkey with a user-supplied name", async () => {
    renderPasskeys();

    fireEvent.click(await screen.findByRole("button", { name: "Add passkey" }));
    fireEvent.change(screen.getByLabelText("Passkey name"), { target: { value: "YubiKey" } });
    fireEvent.click(screen.getByRole("button", { name: "Register passkey" }));

    await waitFor(() => {
      expect(mockFinishRegistration).toHaveBeenCalledWith({
        body: {
          challenge_token: "tok-1",
          credential: { id: "cred-1", type: "public-key" },
          name: "YubiKey",
        },
      });
    });
  });

  it("renames and removes an existing passkey", async () => {
    renderPasskeys();

    expect(await screen.findByText("MacBook Touch ID")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Rename" }));
    fireEvent.change(screen.getByLabelText("Passkey name"), { target: { value: "Work Laptop" } });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => {
      expect(mockRenameWebPasskey).toHaveBeenCalledWith({
        body: { name: "Work Laptop" },
        path: { passkey_id: 42 },
      });
    });

    fireEvent.click(screen.getByRole("button", { name: "Remove" }));
    fireEvent.click(screen.getByRole("button", { name: "Confirm remove" }));

    await waitFor(() => {
      expect(mockDeleteWebPasskey).toHaveBeenCalledWith({
        path: { passkey_id: 42 },
      });
    });
  });
});
