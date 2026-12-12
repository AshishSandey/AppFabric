import { expect, test } from "@playwright/test";

const KEYCLOAK_URL = process.env.KEYCLOAK_URL ?? "http://localhost:8081";
const OPERATOR_HEADERS = {
  "X-Actor-Role": "operator",
  "Content-Type": "application/json",
};

test.describe("Tenant creation journey up to user creation", () => {
  test("creates tenant, verifies Keycloak realm & subscription, and creates a tenant user", async ({
    request,
  }) => {
    const suffix = `${Date.now()}-${Math.floor(Math.random() * 1000)}`;
    const slug = `pw-tenant-${suffix}`;
    const tenantName = `Playwright Tenant ${suffix}`;

    // 1. Control plane health check
    const healthRes = await request.get("/healthz");
    expect(healthRes.status()).toBe(200);

    // 2. Create tenant (provisions Keycloak realm + default free IAM subscription)
    const createRes = await request.post("/api/v1/tenants", {
      data: { name: tenantName, slug },
    });
    expect(createRes.status()).toBe(201);
    const tenant = await createRes.json();
    expect(tenant.id).toBeTruthy();
    expect(tenant.slug).toBe(slug);
    expect(tenant.status).toBe("ready");
    expect(tenant.realm_id).toBe(slug);

    // 3. Fetch created tenant via GET /api/v1/tenants/{id}
    const getRes = await request.get(`/api/v1/tenants/${tenant.id}`);
    expect(getRes.status()).toBe(200);
    const fetched = await getRes.json();
    expect(fetched.id).toBe(tenant.id);

    // 4. Verify default IAM subscription was auto-enrolled
    const subsRes = await request.get(`/api/v1/tenants/${tenant.id}/subscriptions`, {
      headers: OPERATOR_HEADERS,
    });
    expect(subsRes.status()).toBe(200);
    const subsBody = await subsRes.json();
    const iamSub = subsBody.subscriptions.find((s: { component: string }) => s.component === "iam");
    expect(iamSub).toBeTruthy();
    expect(iamSub.plan).toBe("free");

    // 5. Verify pre-flight IAM user quota check allows user creation
    const quotaRes = await request.post(`/api/v1/tenants/${tenant.id}/usage/check`, {
      headers: OPERATOR_HEADERS,
      data: {
        component: "iam",
        metric: "users_count",
        requested_delta: 1,
      },
    });
    expect(quotaRes.status()).toBe(200);
    const quota = await quotaRes.json();
    expect(quota.allowed).toBe(true);

    // 6. Verify tenant's Keycloak realm OIDC discovery is live
    const oidcRes = await request.get(
      `${KEYCLOAK_URL}/realms/${slug}/.well-known/openid-configuration`
    );
    expect(oidcRes.status()).toBe(200);
    const oidc = await oidcRes.json();
    expect(oidc.issuer).toContain(`/realms/${slug}`);

    // 7. Obtain Keycloak master admin token & create a user in the tenant realm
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
    const { access_token: adminToken } = await tokenRes.json();
    expect(adminToken).toBeTruthy();

    const username = `user-${suffix}`;
    const userEmail = `${username}@example.com`;
    const createUserRes = await request.post(`${KEYCLOAK_URL}/admin/realms/${slug}/users`, {
      headers: {
        Authorization: `Bearer ${adminToken}`,
        "Content-Type": "application/json",
      },
      data: {
        username,
        email: userEmail,
        enabled: true,
        emailVerified: true,
        credentials: [
          {
            type: "password",
            value: "TestPass123!",
            temporary: false,
          },
        ],
      },
    });
    expect(createUserRes.status()).toBe(201);

    // 8. Verify user exists in the tenant realm
    const listUsersRes = await request.get(
      `${KEYCLOAK_URL}/admin/realms/${slug}/users?username=${encodeURIComponent(username)}`,
      {
        headers: { Authorization: `Bearer ${adminToken}` },
      }
    );
    expect(listUsersRes.status()).toBe(200);
    const users = await listUsersRes.json();
    expect(users).toHaveLength(1);
    expect(users[0].username).toBe(username);
    expect(users[0].email).toBe(userEmail);
  });
});
