import { expect, test } from "@playwright/test";

const OPERATOR_HEADERS = {
  "X-Actor-Role": "operator",
  "Content-Type": "application/json",
};

test.describe("Free-tier metering and quota enforcement", () => {
  test("enforces IAM 30-user hard_block cap and idempotency", async ({ request }) => {
    const suffix = `${Date.now()}-${Math.floor(Math.random() * 1000)}`;
    const createRes = await request.post("/api/v1/tenants", {
      data: { name: `Quota IAM ${suffix}`, slug: `quota-iam-${suffix}` },
    });
    expect(createRes.status()).toBe(201);
    const tenant = await createRes.json();

    const idempKey = `iam-gauge-30-${suffix}`;
    const recordRes = await request.post(`/api/v1/tenants/${tenant.id}/usage`, {
      headers: OPERATOR_HEADERS,
      data: {
        component: "iam",
        metric: "users_count",
        mode: "gauge",
        value: 30,
        idempotency_key: idempKey,
      },
    });
    expect(recordRes.status()).toBe(200);
    const rec = await recordRes.json();
    expect(rec.current).toBe(30);
    expect(rec.limit).toBe(30);
    expect(rec.remaining).toBe(0);
    expect(rec.deduplicated).toBe(false);

    // Replaying the same idempotency_key must deduplicate.
    const replayRes = await request.post(`/api/v1/tenants/${tenant.id}/usage`, {
      headers: OPERATOR_HEADERS,
      data: {
        component: "iam",
        metric: "users_count",
        mode: "gauge",
        value: 30,
        idempotency_key: idempKey,
      },
    });
    expect(replayRes.status()).toBe(200);
    const replay = await replayRes.json();
    expect(replay.deduplicated).toBe(true);

    // Pre-flight check for +1 user must hard-block at 30/30.
    const checkRes = await request.post(`/api/v1/tenants/${tenant.id}/usage/check`, {
      headers: OPERATOR_HEADERS,
      data: {
        component: "iam",
        metric: "users_count",
        requested_delta: 1,
      },
    });
    expect(checkRes.status()).toBe(200);
    const check = await checkRes.json();
    expect(check.allowed).toBe(false);
    expect(check.enforcement).toBe("hard_block");
    expect(check.current).toBe(30);
    expect(check.limit).toBe(30);
    expect(check.remaining).toBe(0);
  });

  test("allows uncapped Events on free tier and enforces tenant isolation", async ({ request }) => {
    const suffix = `${Date.now()}-${Math.floor(Math.random() * 1000)}`;
    const createRes = await request.post("/api/v1/tenants", {
      data: { name: `Quota Events ${suffix}`, slug: `quota-evt-${suffix}` },
    });
    expect(createRes.status()).toBe(201);
    const tenant = await createRes.json();

    // Enroll in events free plan.
    const subRes = await request.put(`/api/v1/tenants/${tenant.id}/subscriptions/events`, {
      headers: OPERATOR_HEADERS,
      data: { plan: "free", status: "active", isolation_mode: "shared_pool" },
    });
    expect(subRes.status()).toBe(201);

    // Record 10,000 monthly events (no cap).
    const recordRes = await request.post(`/api/v1/tenants/${tenant.id}/usage`, {
      headers: OPERATOR_HEADERS,
      data: {
        component: "events",
        metric: "monthly_events",
        mode: "delta",
        value: 10000,
        idempotency_key: `events-10k-${suffix}`,
      },
    });
    expect(recordRes.status()).toBe(200);
    const rec = await recordRes.json();
    expect(rec.current).toBe(10000);
    expect(rec.limit).toBe(-1);

    // Next event check must still be allowed (uncapped).
    const checkRes = await request.post(`/api/v1/tenants/${tenant.id}/usage/check`, {
      headers: OPERATOR_HEADERS,
      data: {
        component: "events",
        metric: "monthly_events",
        requested_delta: 1,
      },
    });
    expect(checkRes.status()).toBe(200);
    const check = await checkRes.json();
    expect(check.allowed).toBe(true);
    expect(check.limit).toBe(-1);

    // Cross-tenant usage read must return 403 Forbidden.
    const crossRes = await request.get(`/api/v1/tenants/${tenant.id}/usage`, {
      headers: {
        "X-Actor-Role": "tenant",
        "X-Tenant-ID": "other-tenant-id",
      },
    });
    expect(crossRes.status()).toBe(403);
  });
});
