# Multi-Tenant Identity & Deployment Modes

## What it does

AppFabric models a **Client → Tenant** hierarchy where one organization can own multiple isolated tenant realms—such as `acme-dev` and `acme-prod`—and administer all of them from a single Console SSO login. Each tenant can run in `shared_pool`, `dedicated`, or `self_hosted` isolation mode depending on compliance and infrastructure needs.

---

## How it works

```mermaid
sequenceDiagram
    participant Jane as Jane (Tenant Admin)
    participant Home as Home SSO Realm (appfabric)
    participant Switcher as Console Tenant Switcher
    participant Target as Target Tenant Realm (acme-dev / acme-prod)

    Jane->>Home: 1. Sign in once (OIDC PKCE S256)
    Home-->>Jane: 2. Home SSO session established
    Jane->>Switcher: 3. Select acme-prod in Active tenant
    Switcher->>Target: 4. Silent OIDC broker check (idpHint: appfabric)
    Target->>Home: 5. Verify active Home SSO session
    Home-->>Target: 6. Broker assertion + First Broker Login link
    Target-->>Jane: 7. Realm-scoped token for acme-prod
```

**Acme Corp** registers as a **Client** (`acme`) and provisions two tenants: `acme-dev` (`shared_pool`) and `acme-prod` (`dedicated`). **Jane** signs into the AppFabric Console once against the local `appfabric` Home realm. When she switches from `acme-dev` to `acme-prod` in the top-bar **Active tenant** selector, AppFabric silently brokers her Home SSO session into the target tenant realm—no second password prompt required.

- **Strict realm isolation:** Users, clients, roles, and sessions in `acme-dev` are completely separate from `acme-prod`.
- **Self-contained deployments:** Dedicated and self-hosted deployments run their own standalone identity instance and never trust or broker back to a shared platform instance.

---

## Key options & reference

### Isolation modes

| Mode (`isolation_mode`) | Where It Runs | Typical Use Case | Billing / Plan Support |
|---|---|---|---|
| `shared_pool` | Shared multi-tenant AppFabric cluster (isolated per-tenant realm) | Dev/staging (`acme-dev`) and standard SaaS workloads | `free`, `pro` |
| `dedicated` | Dedicated single-tenant AppFabric IAM instance | Production workloads (`acme-prod`) requiring resource isolation | `dedicated` |
| `self_hosted` | Customer-managed infrastructure running the AppFabric stack | Air-gapped or strict data-residency deployments | Self-hosted deployment |

### Control Plane APIs (Clients & Tenants)

| Endpoint | Purpose | Request Fields | Key Status Codes |
|---|---|---|---|
| `POST /api/v1/clients` | Register a Client organization | `slug`, `name` | `201 Created`, `400 invalid client`, `409 client already exists` |
| `GET /api/v1/clients` | List registered Clients | — | `200 OK` (`{"clients": [...]}`) |
| `POST /api/v1/tenants` | Create a Tenant and provision its isolated IAM realm | `name`, `slug`, `client_id` (optional), `plan` (default `free`), `isolation_mode` (default `shared_pool`) | `201 Created`, `400 invalid tenant`, `409 tenant already exists`, `502 iam_provision_failed` |
| `GET /api/v1/tenants` | List Tenants (filter with `?client_id=<id>`) | Query: `client_id` | `200 OK` (`{"tenants": [...]}`) |

---

## Try It Out: Provision tenants under a Client and switch realms

### Prerequisites

- AppFabric Control Plane API running on `http://localhost:8080` and Console running on `http://localhost:5173`.
- Signed into the Console as an **Operator** or **Tenant Admin** (such as **Jane**).

### Steps

1. Register the **Acme Corp** client via the Control Plane API:

```bash
curl -s -X POST http://localhost:8080/api/v1/clients \
  -H "Content-Type: application/json" \
  -d '{"slug": "acme", "name": "Acme Corp"}'
```

2. Create `acme-dev` (`shared_pool`) and `acme-prod` (`dedicated`) linked to the returned `client_id`:

```bash
curl -s -X POST http://localhost:8080/api/v1/tenants \
  -H "Content-Type: application/json" \
  -d '{"client_id": "<client-id>", "name": "Acme Dev", "slug": "acme-dev", "isolation_mode": "shared_pool"}'

curl -s -X POST http://localhost:8080/api/v1/tenants \
  -H "Content-Type: application/json" \
  -d '{"client_id": "<client-id>", "name": "Acme Prod", "slug": "acme-prod", "isolation_mode": "dedicated"}'
```

3. In the Console, use the top-bar **Active tenant** dropdown to switch from `Acme Dev (acme-dev)` to `Acme Prod (acme-prod)`.

![Switch between isolated tenant realms in the top-bar Active tenant selector](./assets/multi-tenancy-and-sso/01-tenant-switcher.png)

4. Navigate to **IAM → Settings** to inspect the active **Plan** and **Isolation Mode** (`shared_pool` or `dedicated`) for the selected tenant.

![Inspect isolation mode and plan settings under IAM Settings](./assets/multi-tenancy-and-sso/02-isolation-modes.png)

> [!NOTE]
![tenant switcher](./assets/multi-tenancy-and-sso/01-tenant-switcher.png)

![isolation modes](./assets/multi-tenancy-and-sso/02-isolation-modes.png)

### Expected result

Both `acme-dev` and `acme-prod` return `201 Created` with `"status": "ready"`, appear in the top-bar **Active tenant** selector, and load their own isolated IAM directory without prompting Jane to log in again.

---

## Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| `POST /api/v1/tenants` returns `502 iam_provision_failed` | The Control Plane could not reach the IAM service or realm provisioning failed. | Verify the IAM service is healthy, then retry `POST /api/v1/tenants` with the same `slug`. |
| Switching tenants prompts for login or fails silently | Browser blocked third-party cookies/iframe checks or the target realm lacks the `appfabric` Home IdP configuration. | Verify the Console origin is allowed in the realm's admin client settings and that the `appfabric` OIDC Identity Provider is enabled in the target realm. |
| Tenant Admin sees `403 forbidden` when selecting `dedicated` | Self-serve `tenant_admin` callers cannot self-assign `dedicated` isolation mode or quota overrides via subscription updates. | Have a platform **Operator** apply `dedicated` isolation or custom overrides in **IAM → Settings**. |
