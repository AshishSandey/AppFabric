# Single-Page Apps, APIs & Machine-to-Machine (M2M) Auth

## 1. What it does

Configure OIDC clients for every application architecture: browser Single-Page Apps (public clients with PKCE), backend APIs, and headless Machine-to-Machine (M2M) workers using `client_credentials`, plus custom JWT claim mappers.

---

## 2. How it works

**Acme Corp** runs two workloads in `acme-dev`: `acme-web` (a React SPA) and `acme-worker` (a background billing job). **Sam** configures `acme-web` as a public PKCE client and `acme-worker` as a confidential M2M client with an `org_id` claim mapped into every JWT.

```mermaid
flowchart LR
    SPA["acme-web (SPA)<br/>Public + PKCE S256"] --> IAM["AppFabric IAM<br/>(acme-dev)"]
    Worker["acme-worker (Backend)<br/>Confidential + client_credentials"] --> IAM
    IAM --> Mappers["Client Scopes & Protocol Mappers<br/>(Add org_id claim)"]
    Mappers --> JWT["Tailored Access Token (JWT)<br/>for acme-api"]
```

- **Public clients:** Cannot store secrets safely; use Authorization Code + `PKCE S256` with strict **Valid redirect URIs** and **Web origins**.
- **Confidential M2M clients:** Authenticate with `client_id` + `client_secret` via `grant_type=client_credentials` (Service accounts).
- **Protocol mappers:** Inject custom user attributes or hardcoded tenant metadata (like `org_id`) directly into access and ID tokens.

---

## 3. Key options / reference table

| Client Pattern | Client Authentication | Flows Enabled | Token Endpoint Grant |
|---|---|---|---|
| **SPA / Mobile App** (`acme-web`) | `Off` (Public) | **Standard flow** + `PKCE S256` | `authorization_code` |
| **Backend M2M Worker** (`acme-worker`) | `On` (Confidential) | **Service accounts roles** | `client_credentials` |
| **Confidential Web App (SSR)** | `On` (Confidential) | **Standard flow** | `authorization_code` |
| **JWT Claim Mappers** | N/A | **Client → Client scopes → `<client>-dedicated` → Add mapper** | Adds claims to `access_token` / `id_token` |

---

## 4. Try It Out

### Prerequisites

- Signed in to the AppFabric Console as a **Tenant Admin** or **Tenant Developer**.
- Active tenant set to **Acme Dev (`acme-dev`)** in the top-bar tenant switcher.

### Steps

1. Open **IAM → Directory → Clients** and click **Create client**.
2. Set **Client type** to `OpenID Connect`, **Client ID** to `acme-worker`, and click **Next**.
3. Turn **Client authentication** **On** (making it a confidential client), uncheck **Standard flow**, check **Service accounts roles**, and click **Next** → **Save**.

![Public vs Confidential client capability config](./assets/apps-and-m2m-clients/01-public-vs-confidential.png)

> [!NOTE]
![public vs confidential](./assets/apps-and-m2m-clients/01-public-vs-confidential.png)

4. Open the **Credentials** tab on `acme-worker` and copy the **Client Secret**.

![M2M client credentials tab](./assets/apps-and-m2m-clients/02-m2m-credentials.png)

> [!NOTE]
![m2m credentials](./assets/apps-and-m2m-clients/02-m2m-credentials.png)

5. Add a custom JWT claim mapper: open **Client scopes → `acme-worker-dedicated` → Add mapper → By configuration → Hardcoded claim**.
6. Set **Name** and **Token Claim Name** to `org_id`, **Claim value** to `acme-dev`, enable **Add to access token**, and click **Save**.

![Custom JWT claim mapper configuration](./assets/apps-and-m2m-clients/03-jwt-mappers.png)

> [!NOTE]
![jwt mappers](./assets/apps-and-m2m-clients/03-jwt-mappers.png)

7. Fetch an M2M access token using `client_credentials`:

```bash
curl -s -X POST "http://localhost:8081/realms/acme-dev/protocol/openid-connect/token" \
  -H "Content-Type: application/x-www-form-urlencoded" \
  -d "grant_type=client_credentials" \
  -d "client_id=acme-worker" \
  -d "client_secret=<CLIENT_SECRET>"
```

### Expected result

The token endpoint returns HTTP `200` with an `access_token`. Decoding the JWT payload shows `"azp": "acme-worker"` and `"org_id": "acme-dev"`.

---

## 5. Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| `unauthorized_client: Client is not allowed to initiate browser login` | Trying `authorization_code` on an M2M-only client | Enable **Standard flow** on the client, or use `grant_type=client_credentials` |
| `invalid_client: Invalid client credentials` | Wrong `client_secret` or **Client authentication** is turned **Off** | Verify **Client authentication** is **On** and copy the latest secret from **Credentials** |
| Custom claim (`org_id`) missing from access token | **Add to access token** is turned **Off** on the mapper | Open **Client scopes → `<client>-dedicated` → `<mapper>`** and enable **Add to access token** |
| `Service accounts roles` checkbox is disabled | **Client authentication** is turned **Off** | Turn **Client authentication** **On** under **Settings → Capability config** first |
