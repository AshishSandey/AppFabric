import { expect, test } from "@playwright/test";

const KEYCLOAK_URL = process.env.KEYCLOAK_URL ?? "http://localhost:8081";
const UI_URL = process.env.UI_URL ?? "http://localhost:5174";

test.beforeAll(async ({ request }) => {
  // Ensure master security-admin-console allows UI_URL redirectUris/webOrigins for the test port.
  const tokenRes = await request.post(
    `${KEYCLOAK_URL}/realms/master/protocol/openid-connect/token`,
    {
      form: {
        grant_type: "password",
        client_id: "admin-cli",
        username: process.env.KEYCLOAK_ADMIN ?? "admin",
        password: process.env.KEYCLOAK_ADMIN_PASSWORD ?? "admin",
      },
    }
  );
  expect(tokenRes.status()).toBe(200);
  const { access_token: token } = await tokenRes.json();

  const clientsRes = await request.get(
    `${KEYCLOAK_URL}/admin/realms/master/clients?clientId=security-admin-console`,
    { headers: { Authorization: `Bearer ${token}` } }
  );
  expect(clientsRes.status()).toBe(200);
  const clients = await clientsRes.json();
  const client = clients[0];
  const origin = new URL(UI_URL).origin;
  const redirectUris = Array.from(new Set([...(client.redirectUris ?? []), `${origin}/*`]));
  const webOrigins = Array.from(new Set([...(client.webOrigins ?? []), origin, "+"]));

  const updateRes = await request.put(
    `${KEYCLOAK_URL}/admin/realms/master/clients/${client.id}`,
    {
      headers: {
        Authorization: `Bearer ${token}`,
        "Content-Type": "application/json",
      },
      data: {
        ...client,
        standardFlowEnabled: true,
        publicClient: true,
        attributes: {
          ...(client.attributes ?? {}),
          "pkce.code.challenge.method": "S256",
        },
        redirectUris,
        webOrigins,
      },
    }
  );
  expect(updateRes.status()).toBe(204);
});

test("Login via OAuth2 PKCE and open IAM Admin Console via SSO without errors", async ({
  page,
}) => {
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(`pageerror: ${e.message}`));
  page.on("console", (m) => {
    if (m.type() === "error") errors.push(`console.error: ${m.text()}`);
  });

  await page.goto(UI_URL, { waitUntil: "networkidle" });

  // 1. Pre-auth LoginPage with tenant selector -> Sign in as Platform Operator (master)
  await page.getByRole("button", { name: /Sign in with Keycloak/i }).click();
  await page.waitForURL(/8081/);
  await page.fill("#username", "admin");
  await page.fill("#password", "admin");
  await page.click("#kc-login");

  // 2. Redirected back to Console authenticated
  await page.waitForURL(new RegExp(new URL(UI_URL).port), { timeout: 15000 });
  await page.waitForTimeout(1500);

  // 3. Create a fresh tenant if none exists, then open IAM -> Admin Console
  const suffix = Date.now();
  await page.getByRole("button", { name: /New Tenant/i }).click();
  await page.getByLabel("Tenant Name").fill(`SSO Tenant ${suffix}`);
  await page.getByLabel("Slug").fill(`sso-${suffix}`);
  await page.getByRole("button", { name: /Create Tenant/i }).click();
  await page.waitForTimeout(1500);

  await page.getByRole("button", { name: "IAM", exact: true }).click();
  await page.getByRole("button", { name: "Users", exact: true }).click();
  await page.waitForTimeout(4000);

  const mainText = await page.locator("main").first().innerText();
  if (errors.length > 0) console.log("CAPTURED ERRORS:\n" + errors.join("\n"));
  expect(mainText).not.toContain("Keycloak Admin UI could not be loaded");
  expect(mainText).not.toContain("Invalid parameter: redirect_uri");
  expect(mainText).not.toContain("Cannot read properties of undefined");
  await expect(page.locator("#kc-main-content-page-container")).toBeVisible();
  await expect(page.locator("#kc-main-content-page-container")).toContainText("Users");
  await expect(page.getByRole("tablist").first()).not.toContainText("Overview");
  await expect(page.locator(".af-kc-embed .pf-v5-c-page__sidebar")).toBeHidden();

  // 4. Click integrated IAM sub-menu ("Clients") in AppShell sidebar
  await page.getByRole("button", { name: "Clients", exact: true }).click();
  await page.waitForTimeout(1500);
  await expect(page.locator("#kc-main-content-page-container")).toContainText("Clients");

  // 5. Click Keycloak's internal horizontal tab ("Initial access token") — must NOT reload host app
  await page
    .locator(".af-kc-embed .pf-v5-c-tabs a", { hasText: "Initial access token" })
    .click();
  await page.waitForTimeout(1000);
  await expect(page.locator("h1").first()).toContainText("IAM");
  await expect(page.locator("#kc-main-content-page-container")).toContainText(
    "Initial access token"
  );
  expect(errors).toEqual([]);
});
