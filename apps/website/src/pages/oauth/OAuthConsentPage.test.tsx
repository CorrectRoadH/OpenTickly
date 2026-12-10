/* @vitest-environment jsdom */
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { WebApiError } from "../../shared/api/web-client.ts";
import { OAuthConsentPage } from "./OAuthConsentPage.tsx";

const hooks = vi.hoisted(() => ({
  requestQuery: vi.fn(),
  decide: vi.fn(),
  decisionState: { isPending: false },
  toastError: vi.fn(),
}));

vi.mock("../../shared/query/web-shell-oauth.ts", () => ({
  useOAuthAuthorizationRequestQuery: (id: string) => hooks.requestQuery(id),
  useOAuthDecisionMutation: () => ({ ...hooks.decisionState, mutateAsync: hooks.decide }),
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: (key: string, options?: Record<string, string>) =>
      options ? `${key} ${Object.values(options).join(" ")}` : key,
  }),
}));

vi.mock("sonner", () => ({ toast: { error: hooks.toastError } }));

const pendingRequest = {
  client_name: "Claude",
  client_host: "claude.ai",
  redirect_host: "claude.ai",
  scopes: ["time:write", "time:read"],
  expires_at: "2026-12-10T10:10:00Z",
};

const assign = vi.fn();

describe("OAuthConsentPage", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    vi.stubGlobal("location", {
      assign,
      origin: "http://localhost",
      pathname: "/oauth/consent",
      search: "?request=req-1",
    });
  });

  afterEach(() => vi.unstubAllGlobals());

  it("shows the client, its host, the redirect host, and plain-language scopes", () => {
    hooks.requestQuery.mockReturnValue({ isPending: false, isError: false, data: pendingRequest });
    render(<OAuthConsentPage requestId="req-1" sessionEmail="me@example.com" />);

    expect(hooks.requestQuery).toHaveBeenCalledWith("req-1");
    expect(screen.getByRole("heading", { level: 1 }).textContent).toContain("Claude");
    expect(screen.getByTestId("oauth-consent-client-host").textContent).toContain("claude.ai");
    expect(screen.getByTestId("oauth-consent-redirect-host").textContent).toBe("claude.ai");
    const scopes = screen.getByTestId("oauth-consent-scopes").textContent ?? "";
    expect(scopes.indexOf("oauthConsent.scopeTimeRead")).toBeLessThan(
      scopes.indexOf("oauthConsent.scopeTimeWrite"),
    );
    expect(screen.getByText("oauthConsent.signedInAs me@example.com")).toBeTruthy();
  });

  it("labels a dynamically registered client without a host as unverified", () => {
    const { client_host: _omitted, ...dcrRequest } = pendingRequest;
    hooks.requestQuery.mockReturnValue({ isPending: false, isError: false, data: dcrRequest });
    render(<OAuthConsentPage requestId="req-1" sessionEmail="me@example.com" />);

    expect(screen.getByTestId("oauth-consent-client-unverified").textContent).toContain(
      "oauthConsent.unverifiedLabel",
    );
    expect(screen.queryByTestId("oauth-consent-client-host")).toBeNull();
  });

  it("explains when the instance cannot connect apps", () => {
    hooks.requestQuery.mockReturnValue({
      isPending: false,
      isError: true,
      error: new WebApiError("unavailable", 503, {
        code: "oauth_unavailable",
        message: "unavailable",
      }),
      refetch: vi.fn(),
    });
    render(<OAuthConsentPage requestId="req-1" sessionEmail="me@example.com" />);

    expect(screen.getByTestId("oauth-consent-unavailable")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "oauthConsent.retry" })).toBeNull();
  });

  it("asks for read access only when no scope was requested", () => {
    hooks.requestQuery.mockReturnValue({
      isPending: false,
      isError: false,
      data: { ...pendingRequest, scopes: [] },
    });
    render(<OAuthConsentPage requestId="req-1" sessionEmail="me@example.com" />);

    expect(screen.getByTestId("oauth-consent-scopes").textContent).toBe(
      "oauthConsent.scopeTimeRead",
    );
  });

  it.each([
    ["approve", "oauth-consent-approve", "https://claude.ai/cb?code=c&state=s&iss=i"],
    ["deny", "oauth-consent-deny", "https://claude.ai/cb?error=access_denied&state=s&iss=i"],
  ])("navigates to redirect_to after %s", async (decision, testId, redirectTo) => {
    hooks.requestQuery.mockReturnValue({ isPending: false, isError: false, data: pendingRequest });
    hooks.decide.mockResolvedValue({ redirect_to: redirectTo });
    render(<OAuthConsentPage requestId="req-1" sessionEmail="me@example.com" />);

    fireEvent.click(screen.getByTestId(testId));

    await waitFor(() => expect(assign).toHaveBeenCalledWith(redirectTo));
    expect(hooks.decide).toHaveBeenCalledWith(decision);
  });

  it("reports a failed decision instead of failing silently", async () => {
    hooks.requestQuery.mockReturnValue({ isPending: false, isError: false, data: pendingRequest });
    hooks.decide.mockRejectedValue(new WebApiError("boom", 500, { message: "boom" }));
    render(<OAuthConsentPage requestId="req-1" sessionEmail="me@example.com" />);

    fireEvent.click(screen.getByTestId("oauth-consent-approve"));

    await waitFor(() =>
      expect(hooks.toastError).toHaveBeenCalledWith("oauthConsent.decisionFailed"),
    );
    expect(assign).not.toHaveBeenCalled();
    expect((screen.getByTestId("oauth-consent-approve") as HTMLButtonElement).disabled).toBe(false);
  });

  it("shows the expired page when the request is consumed during the decision", async () => {
    hooks.requestQuery.mockReturnValue({ isPending: false, isError: false, data: pendingRequest });
    hooks.decide.mockRejectedValue(new WebApiError("gone", 404, null));
    render(<OAuthConsentPage requestId="req-1" sessionEmail="me@example.com" />);

    fireEvent.click(screen.getByTestId("oauth-consent-approve"));

    expect(await screen.findByTestId("oauth-consent-expired")).toBeTruthy();
    expect(assign).not.toHaveBeenCalled();
  });

  it("shows a clear error and never redirects when the request is unknown or expired", () => {
    hooks.requestQuery.mockReturnValue({
      isPending: false,
      isError: true,
      error: new WebApiError("not found", 404, {
        code: "authorization_request_not_found",
        message: "not found",
      }),
      refetch: vi.fn(),
    });
    render(<OAuthConsentPage requestId="req-1" sessionEmail="me@example.com" />);

    expect(screen.getByTestId("oauth-consent-expired")).toBeTruthy();
    expect(screen.getByText("oauthConsent.expiredTitle")).toBeTruthy();
    expect(screen.queryByTestId("oauth-consent-approve")).toBeNull();
    expect(assign).not.toHaveBeenCalled();
  });

  it("offers a retry when loading fails for another reason", () => {
    const refetch = vi.fn();
    hooks.requestQuery.mockReturnValue({
      isPending: false,
      isError: true,
      error: new WebApiError("down", 500, { code: "internal", message: "down" }),
      refetch,
    });
    render(<OAuthConsentPage requestId="req-1" sessionEmail="me@example.com" />);

    fireEvent.click(screen.getByRole("button", { name: "oauthConsent.retry" }));
    expect(refetch).toHaveBeenCalled();
  });

  it("explains a link without a request id", () => {
    render(<OAuthConsentPage sessionEmail="me@example.com" />);

    expect(screen.getByTestId("oauth-consent-missing")).toBeTruthy();
    expect(hooks.requestQuery).not.toHaveBeenCalled();
  });
});
