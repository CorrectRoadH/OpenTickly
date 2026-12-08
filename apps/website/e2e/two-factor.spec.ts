import { expect, test, type Page } from "@playwright/test";
import { TOTP } from "otpauth";
import { join } from "node:path";

import { loginE2eUser, registerE2eUser } from "./fixtures/e2e-auth.ts";

const screenshotDir = process.env.OPENTICKLY_TWO_FACTOR_SCREENSHOT_DIR;

async function logOut(page: Page) {
  await page.getByRole("button", { name: "Profile menu" }).click();
  await page.getByRole("menuitem", { name: "Log out" }).click();
  await expect(page.getByTestId("login-page")).toBeVisible();
}

async function startLogin(page: Page, email: string, password: string) {
  const login = page.getByTestId("login-page");
  await login.getByLabel("Email or username").fill(email);
  await login.getByLabel("Password").fill(password);
  await login.getByRole("button", { name: "Log in", exact: true }).click();
  const codeStep = page.getByTestId("login-two-factor");
  await expect(codeStep).toBeVisible();
  return codeStep;
}

async function openProfile(page: Page) {
  await page.goto("/profile");
  await expect(page.getByTestId("profile-page")).toBeVisible();
  return page.getByTestId("profile-two-factor");
}

test("enables two-factor authentication, verifies both login methods, and disables it", async ({
  page,
}, testInfo) => {
  const email = `two-factor-${testInfo.workerIndex}-${Date.now()}@example.com`;
  const password = "secret-pass";
  await registerE2eUser(page, testInfo, { email, fullName: "Two Factor User", password });

  const settings = await openProfile(page);
  await settings.getByRole("button", { name: "Enable two-factor authentication" }).click();
  const passwordStep = settings.getByTestId("two-factor-password");
  await expect(passwordStep).toBeVisible();
  if (screenshotDir)
    await settings.screenshot({ path: join(screenshotDir, "enable-password.png") });
  await passwordStep.getByLabel("Current password").fill(password);
  await passwordStep.getByRole("button", { name: "Continue" }).click();

  const setup = settings.getByTestId("two-factor-setup");
  await expect(setup.getByTestId("two-factor-secret")).not.toBeEmpty();
  const secret = await setup.getByTestId("two-factor-secret").innerText();
  if (screenshotDir) await settings.screenshot({ path: join(screenshotDir, "enable-setup.png") });
  const totp = new TOTP({ secret, algorithm: "SHA1", digits: 6, period: 30 });
  const enrollmentTimestamp = Date.now();
  await setup
    .getByLabel("Authenticator code")
    .fill(totp.generate({ timestamp: enrollmentTimestamp }));
  await setup.getByRole("button", { name: "Enable and generate recovery codes" }).click();

  const recovery = settings.getByTestId("two-factor-recovery");
  await expect(recovery.getByTestId("two-factor-recovery-code")).toHaveCount(10);
  const recoveryCode = await recovery.getByTestId("two-factor-recovery-code").first().innerText();
  if (screenshotDir)
    await settings.screenshot({ path: join(screenshotDir, "enable-recovery.png") });
  await recovery.getByRole("button", { name: "I saved them" }).click();
  await expect(recovery).toBeHidden();
  await expect(settings.getByText("10 recovery codes remaining")).toBeVisible();

  await logOut(page);
  const totpStep = await startLogin(page, email, password);
  if (screenshotDir) await totpStep.screenshot({ path: join(screenshotDir, "login-code.png") });
  // The server accepts one adjacent step. Use a step newer than the one consumed at enrollment.
  const periodMs = totp.period * 1000;
  const nextStepTimestamp = (totp.counter({ timestamp: enrollmentTimestamp }) + 1) * periodMs;
  const loginTimestamp = Math.max(Date.now(), nextStepTimestamp);
  await totpStep
    .getByLabel("Authenticator code")
    .fill(totp.generate({ timestamp: loginTimestamp }));
  await totpStep.getByRole("button", { name: "Verify and log in" }).click();
  await expect(page.getByTestId("app-shell")).toBeVisible();

  await logOut(page);
  const recoveryStep = await startLogin(page, email, password);
  await recoveryStep.getByRole("button", { name: "Use a recovery code" }).click();
  await recoveryStep.getByLabel("Recovery code").fill(recoveryCode);
  await recoveryStep.getByRole("button", { name: "Verify and log in" }).click();
  await expect(page.getByTestId("app-shell")).toBeVisible();

  await openProfile(page);
  await expect(settings.getByText("9 recovery codes remaining")).toBeVisible();
  await settings.getByRole("button", { name: "Disable two-factor authentication" }).click();
  await settings.getByLabel("Current password").fill(password);
  await settings.getByRole("button", { name: "Continue" }).click();
  await expect(
    settings.getByRole("button", { name: "Enable two-factor authentication" }),
  ).toBeVisible();

  await logOut(page);
  await loginE2eUser(page, testInfo, { email, password });
  await expect(page.getByTestId("login-two-factor")).toBeHidden();
});
