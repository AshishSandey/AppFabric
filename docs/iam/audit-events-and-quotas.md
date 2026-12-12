# Audit Logs, Events & Usage

## What it does

AppFabric IAM tracks authentication and admin audit events inside every tenant realm, enforces real-time `iam_users` quota meters with configurable thresholds, and surfaces copy-ready OIDC/Control Plane endpoints for developers. Admins use this to investigate login failures and prevent unexpected quota blocks.

---

## How it works

```mermaid
flowchart TD
    Action["Auth or Admin Action<br/>(Login / Create User)"] --> Events["Directory Events<br/>(IAM → Directory → Events)"]
    Action --> Meter["Usage Meter<br/>(IAM → Usage & Quotas)"]
    Meter --> Check{"Quota Utilization"}
    Check -->|"< 75%"| Normal["Normal<br/>(Allowed)"]
    Check -->|"75–89%"| Warn["Warning<br/>(Amber badge)"]
    Check -->|"≥ 90% + hard_block"| Block["Critical / Hard Block<br/>(User creation blocked at limit)"]
```

In `acme-prod`, **Jane** (Tenant Admin) opens **IAM → Directory → Events** to review failed login attempts, then checks **IAM → Usage & Quotas** to confirm `iam_users` is still in the Normal (`<75%`) zone. Meanwhile, **Sam** (Developer) opens **IAM → Developer** to copy the **OIDC Issuer** and **JWKS URI** for `acme-api` JWT verification.

- **Directory Events** record user logins, token refreshes, and admin changes inside the tenant realm.
- **Usage & Quotas** color-codes consumption: **Normal (`<75%`)**, **Warning (`75–89%`)**, and **Critical / Hard Block (`≥90%`)**.
- **Developer** provides one-click copyable **OIDC Issuer**, **JWKS URI**, and Control Plane `curl` snippets.

---

## Key options & reference

### Quota thresholds & plan limits

| Threshold / Plan | Utilization / Limit | Enforcement | Console Behavior |
|---|---|---|---|
| **Normal** | `<75%` of plan limit | Allowed | Indigo progress bar in **IAM → Usage & Quotas** |
| **Warning** | `75–89%` of plan limit | Allowed (warning) | Amber warning badge in **IAM → Usage & Quotas** |
| **Critical / Hard Block** | `≥90%` of plan limit | `hard_block` | Rose critical badge; user creation in **IAM → Directory → Users** is blocked once `current >= limit` |
| **Free Plan (`free`)** | `30` users / `5` clients | `hard_block` | Default plan for new tenants |
| **Pro Plan (`pro`)** | `5,000` users / `50` clients | `hard_block` | Self-serve upgrade in **IAM → Overview** or **IAM → Settings** |
| **Dedicated Plan (`dedicated`)** | Unlimited (`-1`) | `soft_warn` | Operator-assigned for dedicated deployments |

### OIDC & Control Plane API reference

| Surface | Endpoint | Purpose |
|---|---|---|
| **OIDC Issuer** | `http://localhost:8081/realms/<tenantSlug>` | Token `iss` claim and OIDC discovery base URL |
| **JWKS URI** | `http://localhost:8081/realms/<tenantSlug>/protocol/openid-connect/certs` | Public signing keys for JWT signature verification |
| **Tenant Usage** | `GET /api/v1/tenants/{id}/usage` | Fetch active component meters (`current`, `limit`, `percent_used`, `enforcement`) |
| **Usage Pre-Check** | `POST /api/v1/tenants/{id}/usage/check` | Pre-flight check (`requested_delta`) returning `allowed`, `warning`, and `reason` |
| **CloudEvents Ingest** | `POST /api/v1/events/ingest` | Report metered usage (`appfabric.iam.auth.event`) |

> [!NOTE]
> **IAM → Logs & Events** is currently a Phase 1 placeholder in the Console. Use **IAM → Directory → Events** for live authentication and admin audit events.

---

## Try It Out: Audit events, check quotas, and verify JWKS

### Prerequisites

- Signed into the AppFabric Console for `acme-prod`.
- **Jane** (Tenant Admin) for Directory Events; **Sam** (Tenant Developer) or **Jane** for Usage & Quotas and Developer tabs.

### Steps

1. Navigate to **IAM → Directory → Events** and review the **Login events** and **Admin events** tabs (enable **Save events** under **Realm Settings → Events** if not already active).

![Inspect login and admin audit events in IAM Directory Events](./assets/audit-events-and-quotas/01-directory-events.png)

2. Navigate to **IAM → Usage & Quotas** and inspect the quota bars and threshold legend (`Normal <75%`, `Warning 75–89%`, `Critical / Hard Block ≥90%`).

![View iam_users quota meter and thresholds in IAM Usage & Quotas](./assets/audit-events-and-quotas/02-usage-quotas.png)

3. Navigate to **IAM → Developer** and copy the **OIDC Issuer** and **JWKS URI** for `acme-prod`.

![Copy OIDC Issuer, JWKS URI, and Control Plane snippets in IAM Developer](./assets/audit-events-and-quotas/03-developer-oidc.png)

4. Verify the JWKS endpoint and tenant usage API from a terminal:

```bash
curl -s http://localhost:8081/realms/acme-prod/protocol/openid-connect/certs | head -c 300

curl -s http://localhost:8080/api/v1/tenants/<tenant-id>/usage \
  -H "X-Actor-Role: tenant" \
  -H "X-Tenant-ID: <tenant-id>"
```

> [!NOTE]
![directory events](./assets/audit-events-and-quotas/01-directory-events.png)

![usage quotas](./assets/audit-events-and-quotas/02-usage-quotas.png)

![developer oidc](./assets/audit-events-and-quotas/03-developer-oidc.png)

### Expected result

**IAM → Directory → Events** lists recent login/admin events, **IAM → Usage & Quotas** displays current user and client meters against plan limits, and the JWKS endpoint returns the realm's active public signing keys (`keys` array).

---

## Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| User creation is blocked in **IAM → Directory → Users** | Tenant reached its `hard_block` user limit (`current >= limit`, e.g., 30 users on `free`). | Upgrade the tenant to `pro` in **IAM → Overview** or **IAM → Settings**, or remove inactive users. |
| **IAM → Directory → Events** shows no records | Event persistence is disabled on the tenant realm. | Open **IAM → Directory → Realm Settings → Events** and enable **Save events** for User and Admin events. |
| `GET /api/v1/tenants/{id}/usage` returns `401 unauthorized` | Missing or invalid `X-Actor-Role` header (`operator`, `tenant`, or `component`). | Include `-H "X-Actor-Role: tenant"` and `-H "X-Tenant-ID: <tenant-id>"` (or `X-Actor-Role: operator`). |
