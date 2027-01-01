import { expect, test } from "@playwright/test";

test("instance admin reads live dependency health, searches users and opens settings", async ({
  page,
}) => {
  const { E2E_ADMIN_EMAIL: email, E2E_ADMIN_PASSWORD: password } = process.env;
  if (!email || !password)
    return test.skip(true, "Requires the bootstrapped E2E instance administrator");
  const login = await page.request.post("/web/v1/auth/login", { data: { email, password } });
  expect(login.ok()).toBe(true);
  const onboarding = await page.request.put("/web/v1/onboarding", { data: { version: 1 } });
  expect(onboarding.ok()).toBe(true);
  await page.goto("/instance-admin/overview");
  const admin = page.getByTestId("instance-admin-page");
  await expect(admin).toBeVisible();
  await expect(admin.getByText("Database", { exact: true })).toBeVisible();
  await expect(admin.getByText("Redis", { exact: true })).toBeVisible();
  await admin.locator('a[href="/instance-admin/users"]').click();
  await admin.getByRole("textbox").fill(email);
  await expect(admin.getByText(email, { exact: true })).toBeVisible();
  await admin.locator('a[href="/instance-admin/config"]').click();
  await expect(admin.getByText("Email / SMTP", { exact: true })).toBeVisible();
  await admin.locator('a[href="/instance-admin/sso"]').click();
  await expect(page.getByTestId("instance-admin-sso")).toBeVisible();
  // The disposable E2E instance has no identity provider. Keep SSO disabled.
  const sso = page.getByTestId("instance-admin-sso");
  const endpoint = "/admin/v1/sso/oidc";
  const initial = await (await page.request.get(endpoint)).json();
  expect(initial).toMatchObject({
    enabled: false,
    auto_provision: false,
    allowed_email_domains: [],
    client_secret_configured: false,
  });
  const save = sso.getByRole("button", { name: "Save", exact: true });
  const confirmation = sso.getByRole("checkbox", { name: /I understand/ });
  const domains = sso.getByPlaceholder("example.com, example.org");
  async function saveProvisioning(allowed: string[], anyDomain: boolean) {
    const pending = page.waitForResponse(
      (res) => new URL(res.url()).pathname === endpoint && res.request().method() === "PUT",
    );
    await save.click();
    const response = await pending;
    expect(response.ok()).toBe(true);
    const expected = {
      enabled: false,
      auto_provision: true,
      allowed_email_domains: allowed,
      allow_any_email_domain: anyDomain,
    };
    expect(response.request().postDataJSON()).toMatchObject(expected);
    expect(await response.json()).toMatchObject(expected);
  }
  try {
    await sso.getByRole("switch", { name: "Create accounts automatically" }).click();
    await expect(
      sso.getByRole("alert").filter({ hasText: "With no allowed email domains" }),
    ).toBeVisible();
    await expect(save).toBeDisabled();
    await confirmation.check();
    await saveProvisioning([], true);
    await page.reload();
    await expect(sso).toBeVisible();
    await expect(confirmation).toBeChecked();
    await domains.fill("example.com");
    await expect(confirmation).toHaveCount(0);
    await saveProvisioning(["example.com"], false);
  } finally {
    const current = await (await page.request.get(endpoint)).json();
    const restored = await page.request.put(endpoint, {
      data: {
        revision: current.revision,
        enabled: false,
        provider_name: initial.provider_name,
        issuer_url: initial.issuer_url,
        client_id: initial.client_id,
        auto_provision: false,
        allowed_email_domains: [],
        allow_any_email_domain: false,
      },
    });
    expect(restored.ok()).toBe(true);
  }
});
