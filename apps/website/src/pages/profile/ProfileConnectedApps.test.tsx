/* @vitest-environment jsdom */
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { ProfileConnectedApps } from "./ProfileConnectedApps.tsx";

const hooks = vi.hoisted(() => ({
  grantsQuery: vi.fn(),
  revoke: vi.fn(),
  toastSuccess: vi.fn(),
  toastError: vi.fn(),
}));

vi.mock("../../shared/query/web-shell-oauth.ts", () => ({
  useOAuthGrantsQuery: () => hooks.grantsQuery(),
  useRevokeOAuthGrantMutation: () => ({
    isPending: false,
    isError: false,
    mutateAsync: hooks.revoke,
  }),
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    i18n: { language: "en" },
    t: (key: string, options?: Record<string, string>) =>
      options ? `${key} ${Object.values(options).join(" ")}` : key,
  }),
}));

vi.mock("sonner", () => ({ toast: { success: hooks.toastSuccess, error: hooks.toastError } }));

const grant = {
  id: "grant-1",
  client_name: "Claude",
  client_host: "claude.ai",
  scopes: ["time:read", "time:write"],
  created_at: "2026-12-01T09:00:00Z",
};

describe("ProfileConnectedApps", () => {
  beforeEach(() => vi.resetAllMocks());

  it("shows an empty state when no app is connected", () => {
    hooks.grantsQuery.mockReturnValue({ isPending: false, isError: false, data: [] });
    render(<ProfileConnectedApps />);

    expect(screen.getByTestId("connected-apps-empty").textContent).toBe("connectedApps.empty");
  });

  it("reports a failed load", () => {
    hooks.grantsQuery.mockReturnValue({ isPending: false, isError: true, data: undefined });
    render(<ProfileConnectedApps />);

    expect(screen.getByText("connectedApps.loadFailed")).toBeTruthy();
  });

  it("lists each grant with host, scopes, and times", () => {
    hooks.grantsQuery.mockReturnValue({
      isPending: false,
      isError: false,
      data: [
        grant,
        {
          ...grant,
          id: "grant-2",
          client_name: "Cursor",
          client_host: "cursor.com",
          scopes: ["time:read"],
          last_used_at: "2026-12-09T09:00:00Z",
        },
      ],
    });
    render(<ProfileConnectedApps />);

    const rows = screen.getAllByTestId("connected-app");
    expect(rows).toHaveLength(2);
    expect(rows[0].textContent).toContain("claude.ai");
    expect(rows[0].textContent).toContain(
      "connectedApps.scopeTimeRead, connectedApps.scopeTimeWrite",
    );
    expect(rows[0].textContent).toContain("connectedApps.neverUsed");
    expect(rows[1].textContent).toContain("cursor.com");
    expect(rows[1].textContent).toContain("connectedApps.lastUsedAt");
  });

  it("labels a grant without a client host as unverified", () => {
    const { client_host: _omitted, ...dcrGrant } = grant;
    hooks.grantsQuery.mockReturnValue({ isPending: false, isError: false, data: [dcrGrant] });
    render(<ProfileConnectedApps />);

    expect(screen.getByTestId("connected-app").textContent).toContain("connectedApps.unverified");
  });

  it("revokes only after confirmation", async () => {
    hooks.grantsQuery.mockReturnValue({ isPending: false, isError: false, data: [grant] });
    hooks.revoke.mockResolvedValue(undefined);
    render(<ProfileConnectedApps />);

    fireEvent.click(screen.getByRole("button", { name: "connectedApps.revoke" }));
    const dialog = screen.getByTestId("revoke-connected-app-dialog");
    expect(hooks.revoke).not.toHaveBeenCalled();

    fireEvent.click(within(dialog).getByRole("button", { name: "connectedApps.revokeConfirm" }));

    await waitFor(() => expect(hooks.revoke).toHaveBeenCalledWith("grant-1"));
    await waitFor(() => expect(screen.queryByTestId("revoke-connected-app-dialog")).toBeNull());
    expect(hooks.toastSuccess).toHaveBeenCalledWith("connectedApps.revoked Claude");
  });

  it("keeps the dialog open and reports a failed revoke", async () => {
    hooks.grantsQuery.mockReturnValue({ isPending: false, isError: false, data: [grant] });
    hooks.revoke.mockRejectedValue(new Error("down"));
    render(<ProfileConnectedApps />);

    fireEvent.click(screen.getByRole("button", { name: "connectedApps.revoke" }));
    fireEvent.click(screen.getByRole("button", { name: "connectedApps.revokeConfirm" }));

    await waitFor(() =>
      expect(hooks.toastError).toHaveBeenCalledWith("connectedApps.revokeFailed"),
    );
    expect(screen.getByTestId("revoke-connected-app-dialog")).toBeTruthy();
  });

  it("cancels without revoking", () => {
    hooks.grantsQuery.mockReturnValue({ isPending: false, isError: false, data: [grant] });
    render(<ProfileConnectedApps />);

    fireEvent.click(screen.getByRole("button", { name: "connectedApps.revoke" }));
    fireEvent.click(screen.getByRole("button", { name: "connectedApps.cancel" }));

    expect(screen.queryByTestId("revoke-connected-app-dialog")).toBeNull();
    expect(hooks.revoke).not.toHaveBeenCalled();
  });
});
