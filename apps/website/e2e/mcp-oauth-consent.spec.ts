import { createHash, randomBytes } from "node:crypto";

import { expect, test } from "@playwright/test";

import { completeOnboardingDialogIfVisible, registerE2eUser } from "./fixtures/e2e-auth.ts";

// docs/mcp/oauth.md → "Acceptance": sign in, approve consent, see the grant in
// Connected apps, then revoke it.

const callbackOrigin = "http://127.0.0.1:47321";
const redirectUri = `${callbackOrigin}/callback`;

function base64Url(buffer: Buffer): string {
  return buffer.toString("base64url");
}

test("signs in from the consent link, approves, and revokes the connected app", async ({
  page,
}, testInfo) => {
  const email = `mcp-oauth-${testInfo.workerIndex}-${Date.now()}@example.com`;
  const password = "secret-pass";
  const clientName = `E2E MCP Client ${testInfo.workerIndex}-${Date.now()}`;
  await registerE2eUser(page, testInfo, { email, fullName: "OAuth User", password });
  await page.context().clearCookies();

  const registration = await page.request.post("/oauth/register", {
    data: {
      client_name: clientName,
      redirect_uris: [redirectUri],
      token_endpoint_auth_method: "none",
      grant_types: ["authorization_code", "refresh_token"],
      response_types: ["code"],
    },
  });
  expect(registration.status()).toBe(201);
  const { client_id: clientId } = (await registration.json()) as { client_id: string };

  const metadata = await page.request.get("/.well-known/oauth-protected-resource/mcp");
  expect(metadata.ok()).toBe(true);
  const { resource } = (await metadata.json()) as { resource: string };

  // The MCP client's loopback callback: answer it locally instead of needing a server.
  await page.route(`${callbackOrigin}/**`, (route) =>
    route.fulfill({
      contentType: "text/html",
      body: "<!doctype html><title>callback</title><p data-testid='oauth-callback'>ok</p>",
    }),
  );

  const verifier = base64Url(randomBytes(32));
  const state = base64Url(randomBytes(16));
  const authorize = new URLSearchParams({
    response_type: "code",
    client_id: clientId,
    redirect_uri: redirectUri,
    code_challenge: base64Url(createHash("sha256").update(verifier).digest()),
    code_challenge_method: "S256",
    state,
    resource,
    scope: "time:read time:write",
  });
  await page.goto(`/oauth/authorize?${authorize}`);

  // No session: the consent page sends us to login and remembers where to return.
  const login = page.getByTestId("login-page");
  await expect(login).toBeVisible();
  await expect(page).toHaveURL(/\/login\?redirect=%2Foauth%2Fconsent%3Frequest%3D/);
  await login.getByLabel("Email or username").fill(email);
  await login.getByLabel("Password").fill(password);
  await login.getByRole("button", { name: "Log in", exact: true }).click();

  const consent = page.getByTestId("oauth-consent-page");
  await expect(consent).toBeVisible();
  await expect(page).toHaveURL(/\/oauth\/consent\?request=/);
  await expect(page.getByRole("heading", { level: 1 })).toContainText(clientName);
  // A DCR client has no client_id host, so the page must flag it as unverified.
  await expect(consent.getByTestId("oauth-consent-client-unverified")).toContainText(
    "Unverified app (dynamically registered)",
  );
  await expect(consent.getByTestId("oauth-consent-redirect-host")).toContainText("127.0.0.1");
  await expect(consent.getByTestId("oauth-consent-scopes")).toContainText(
    "See your workspaces, projects, and time entries",
  );
  await expect(consent.getByTestId("oauth-consent-scopes")).toContainText(
    "Create, change, and delete time entries, and start or stop your timer",
  );

  await consent.getByTestId("oauth-consent-approve").click();
  await expect(page.getByTestId("oauth-callback")).toBeVisible();
  const callback = new URL(page.url());
  expect(`${callback.origin}${callback.pathname}`).toBe(redirectUri);
  expect(callback.searchParams.get("code")).toBeTruthy();
  expect(callback.searchParams.get("state")).toBe(state);
  expect(callback.searchParams.get("iss")).toBeTruthy();

  // Like a real MCP client, redeem the code; the grant counts as connected once
  // it has a live token family.
  const token = await page.request.post("/oauth/token", {
    form: {
      grant_type: "authorization_code",
      code: callback.searchParams.get("code") ?? "",
      redirect_uri: redirectUri,
      client_id: clientId,
      code_verifier: verifier,
      resource,
    },
  });
  expect(token.status()).toBe(200);
  const tokenBody = (await token.json()) as { access_token?: string; refresh_token?: string };
  expect(tokenBody.access_token).toMatch(/^otk_at_/);
  expect(tokenBody.refresh_token).toMatch(/^otk_rt_/);

  await page.goto("/profile");
  await expect(page.getByTestId("profile-page")).toBeVisible();
  await completeOnboardingDialogIfVisible(page);
  const connectedApps = page.getByTestId("profile-connected-apps");
  const app = connectedApps.getByTestId("connected-app").filter({ hasText: clientName });
  await expect(app).toHaveCount(1);
  await expect(app).toContainText("Unverified app (dynamically registered)");
  await expect(app).toContainText("Read time data, Change time entries and timer");

  await app.getByRole("button", { name: "Revoke" }).click();
  const dialog = page.getByTestId("revoke-connected-app-dialog");
  await expect(dialog).toBeVisible();
  await dialog.getByRole("button", { name: "Revoke access" }).click();
  await expect(dialog).toBeHidden();
  await expect(app).toHaveCount(0);
  await expect(connectedApps.getByTestId("connected-apps-empty")).toBeVisible();
});

test("shows a clear error for an unknown consent request", async ({ page }, testInfo) => {
  const email = `mcp-oauth-missing-${testInfo.workerIndex}-${Date.now()}@example.com`;
  await registerE2eUser(page, testInfo, { email, fullName: "OAuth User", password: "secret-pass" });

  await page.goto("/oauth/consent?request=does-not-exist");
  await expect(page.getByTestId("oauth-consent-expired")).toBeVisible();
  await expect(page).toHaveURL(/\/oauth\/consent\?request=does-not-exist$/);
});
