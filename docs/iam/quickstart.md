# Quickstart: Add Login to Your App in 5 Minutes

## 1. What it does

Add standards-based OpenID Connect (OIDC) login with PKCE (`S256`) to any web or mobile application in minutes. Developers get hosted sign-in screens, ID tokens, and access tokens without building password storage or session code.

---

## 2. How it works

**Acme Corp** developer **Sam** needs to add user login to `acme-web` in the `acme-dev` tenant. Instead of writing custom auth endpoints, Sam registers an OIDC client in AppFabric IAM and exchanges an authorization code for verified JWTs.

```mermaid
sequenceDiagram
    participant App as acme-web (SPA)
    participant IAM as AppFabric IAM (acme-dev)
    participant User as Test User

    App->>IAM: GET /protocol/openid-connect/auth (PKCE S256)
    IAM-->>User: Hosted AppFabric sign-in screen
    User->>IAM: Enter credentials
    IAM-->>App: Redirect with ?code=...&state=...
    App->>IAM: POST /protocol/openid-connect/token (code + code_verifier)
    IAM-->>App: id_token + access_token + refresh_token
```

- **No client secret in browsers:** `acme-web` uses a public client with `PKCE S256` (`code_challenge` / `code_verifier`).
- **Tenant-isolated issuer:** Every tenant has its own OIDC issuer URL and JWKS keys.
- **Ready for production:** When Sam promotes `acme-web` to `acme-prod`, only the tenant issuer URL changes.

---

## 3. Key options / reference table

| Setting / Endpoint | Value for `acme-dev` | Purpose |
|---|---|---|
| **OIDC Issuer** | `http://localhost:8081/realms/acme-dev` | Base issuer claim (`iss`) in issued JWTs |
| **Discovery URL** | `http://localhost:8081/realms/acme-dev/.well-known/openid-configuration` | Auto-configures OIDC SDKs |
| **JWKS URI** | `http://localhost:8081/realms/acme-dev/protocol/openid-connect/certs` | Public keys for verifying JWT signatures |
| **Client Authentication** | `Off` (Public client) | Required for browser SPAs and mobile apps |
| **Standard Flow** | `Enabled` + `PKCE S256` | Authorization Code flow with proof key |
| **Valid Redirect URIs** | `http://localhost:3000/callback` | Allowed callback URLs after login |

---

## 4. Try It Out

### Prerequisites

- AppFabric Console running and signed in via **Sign in with SSO**.
- Active tenant selected in the top-bar tenant switcher: **Acme Dev (`acme-dev`)**.
- **IAM** component enrolled for `acme-dev` (see **Components → IAM**).

### Steps

1. In the sidebar, open **IAM → Directory → Clients** and click **Create client**.
2. Set **Client type** to `OpenID Connect` and **Client ID** to `acme-web`, then click **Next**.
3. Keep **Client authentication** turned **Off** (public client) and **Standard flow** checked, then click **Next**.
4. Add `http://localhost:3000/callback` to **Valid redirect URIs** and `http://localhost:3000` to **Web origins**, then click **Save**.
5. Open the **Advanced** tab on `acme-web` and set **Proof Key for Code Exchange Code Challenge Method** to `S256`, then click **Save**.

![Create an OIDC client in IAM Directory](./assets/quickstart/01-create-oidc-client.png)

> [!NOTE]
![create oidc client](./assets/quickstart/01-create-oidc-client.png)

6. Generate a PKCE verifier and challenge in your terminal, then open the authorization URL in a browser:

```bash
# Example authorization URL (replace <CODE_CHALLENGE> with your S256 challenge)
open "http://localhost:8081/realms/acme-dev/protocol/openid-connect/auth?client_id=acme-web&response_type=code&scope=openid%20profile%20email&redirect_uri=http://localhost:3000/callback&code_challenge=<CODE_CHALLENGE>&code_challenge_method=S256"
```

7. Sign in on the hosted login screen with a test user in `acme-dev`.

![AppFabric hosted login screen](./assets/quickstart/02-login-screen.png)

> [!NOTE]
![login screen](./assets/quickstart/02-login-screen.png)

8. Copy the `code` query parameter from the redirect URL and exchange it for tokens:

```bash
curl -s -X POST "http://localhost:8081/realms/acme-dev/protocol/openid-connect/token" \
  -H "Content-Type: application/x-www-form-urlencoded" \
  -d "grant_type=authorization_code" \
  -d "client_id=acme-web" \
  -d "code=<AUTH_CODE>" \
  -d "redirect_uri=http://localhost:3000/callback" \
  -d "code_verifier=<CODE_VERIFIER>"
```

9. Copy the returned `access_token` and inspect its decoded claims (`iss`, `sub`, `azp`). You can also copy the OIDC Issuer and JWKS URI anytime from **IAM → Developer**.

![Decoded JWT claims from acme-dev](./assets/quickstart/03-decoded-token.png)

> [!NOTE]
![decoded token](./assets/quickstart/03-decoded-token.png)

### Expected result

The token endpoint returns HTTP `200` with `access_token`, `id_token`, and `refresh_token`. Decoding the JWT shows `"iss": "http://localhost:8081/realms/acme-dev"` and `"azp": "acme-web"`.

---

## 5. Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| `Invalid parameter: redirect_uri` on login | App callback URL is missing from **Valid redirect URIs** | Add the exact URL (including port and path) in **IAM → Directory → Clients → acme-web → Settings** |
| `PKCE code verifier not specified` on token exchange | `code_verifier` missing or doesn't match `code_challenge` | Send the original `code_verifier` string used to compute the `S256` challenge |
| CORS error calling token or userinfo endpoint from browser | App origin missing from **Web origins** | Add `http://localhost:3000` (or `+`) to **Web origins** on the client |
| JWT signature verification fails in API | API pointing to wrong tenant JWKS URI | Copy the exact **JWKS URI** from **IAM → Developer** for the active tenant |
