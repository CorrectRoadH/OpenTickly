import { expect, test, type Page } from "@playwright/test";

import { registerE2eUser } from "./fixtures/e2e-auth.ts";

async function logOut(page: Page) {
  await page.getByRole("button", { name: "Profile menu" }).click();
  await page.getByRole("menuitem", { name: "Log out" }).click();
  await expect(page.getByTestId("login-page")).toBeVisible();
}

test("registers a passkey, renames it, signs in passwordlessly, and removes it", async ({
  context,
  page,
}, testInfo) => {
  const cdp = await context.newCDPSession(page);
  await cdp.send("WebAuthn.enable");
  const { authenticatorId } = await cdp.send("WebAuthn.addVirtualAuthenticator", {
    options: {
      automaticPresenceSimulation: true,
      hasResidentKey: true,
      hasUserVerification: true,
      isUserVerified: true,
      protocol: "ctap2",
      transport: "internal",
    },
  });

  try {
    const email = `passkey-${testInfo.workerIndex}-${Date.now()}@example.com`;
    await registerE2eUser(page, testInfo, {
      email,
      fullName: "Passkey User",
      password: "secret-pass",
    });

    await page.goto("/profile");
    await expect(page.getByTestId("profile-page")).toBeVisible();
    const passkeys = page.getByTestId("profile-passkeys");
    await expect(passkeys).toBeVisible();

    await passkeys.getByRole("button", { name: "Add passkey" }).click();
    await expect(passkeys.getByTestId("passkey-add-form")).toBeVisible();
    await passkeys.getByLabel("Passkey name").fill("MacBook Touch ID");
    await passkeys.getByRole("button", { name: "Register passkey" }).click();

    const item = passkeys.getByTestId("passkey-item");
    await expect(item).toHaveCount(1);
    await expect(item).toContainText("MacBook Touch ID");

    // Rename passkey
    await item.getByRole("button", { name: "Rename" }).click();
    await item.getByLabel("Passkey name").fill("Work MacBook");
    await item.getByRole("button", { name: "Save" }).click();
    await expect(item).toContainText("Work MacBook");

    // Log out and sign in passwordlessly with the passkey
    await logOut(page);
    const passkeyLoginButton = page.getByTestId("passkey-login-button");
    await expect(passkeyLoginButton).toBeVisible();
    await passkeyLoginButton.click();
    await expect(page.getByTestId("app-shell")).toBeVisible();

    // Verify last used date updated, capture screenshot, then remove passkey
    await page.goto("/profile");
    await expect(page.getByTestId("profile-page")).toBeVisible();
    await expect(passkeys.getByTestId("passkey-item")).toContainText("Work MacBook");
    await expect(passkeys.getByTestId("passkey-item")).toContainText("Last used");
    await page.screenshot({ path: testInfo.outputPath("profile-passkeys.png") });

    await passkeys.getByRole("button", { name: "Remove" }).click();
    await passkeys.getByRole("button", { name: "Confirm remove" }).click();
    await expect(passkeys.getByTestId("passkey-item")).toHaveCount(0);
    await expect(passkeys.getByText("No passkeys registered yet.")).toBeVisible();
  } finally {
    await cdp.send("WebAuthn.removeVirtualAuthenticator", { authenticatorId }).catch(() => {});
  }
});
