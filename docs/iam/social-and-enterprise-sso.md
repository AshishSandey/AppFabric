# Social Login & Enterprise SSO (OIDC / SAML)

## 1. What it does

Let users sign in with consumer social accounts (Google, GitHub) or corporate identity providers (Okta, Microsoft Entra ID) using OIDC or SAML 2.0. AppFabric IAM normalizes external identities into standard tenant tokens for your applications.

---

## 2. How it works

**Sam** enables **Google** social login for self-serve users in `acme-dev`, while **Jane** connects Acme Corp's corporate **Okta** tenant via OIDC/SAML so employees use their work credentials.

```mermaid
sequenceDiagram
    participant App as acme-web
    participant IAM as AppFabric IAM
    participant IdP as External IdP (Google / Okta)

    App->>IAM: Redirect user to sign in
    IAM-->>App: Show login page with "Sign in with Google / Okta"
    IdP<->>IAM: User authenticates at External IdP
    IdP-->>IAM: Return OIDC code or SAML assertion
    IAM->>IAM: First-Broker Login (create/link tenant user)
    IAM-->>App: Issue AppFabric tenant JWTs
```

- **One integration in your app:** `acme-web` only integrates with AppFabric IAM; adding Google or Okta requires zero app code changes.
- **First-broker linking:** Automatically creates or links the tenant user profile on first external sign-in.
- **Per-tenant IdPs:** Each tenant (`acme-dev`, `acme-prod`) maintains its own list of social and enterprise providers.

---

## 3. Key options / reference table

| Setting | Where in Console | Purpose |
|---|---|---|
| **Identity Provider Catalog** | **IAM → Directory → Identity Providers** | Built-in presets for Google, GitHub, Microsoft, plus generic **OpenID Connect v1.0** and **SAML v2.0** |
| **Redirect URI** | Shown at top of **Add provider** form | Callback URL you paste into Google, GitHub, Okta, or Entra ID |
| **Client ID & Client Secret** | **OIDC Provider → Settings** | Credentials issued by the external IdP for AppFabric |
| **Discovery Endpoint** | **OIDC Provider → Import from URL** | Auto-fills Authorization, Token, and JWKS URLs from `.well-known/openid-configuration` |
| **First Login Flow** | **Provider → Settings → First login flow** | Defaults to `first broker login` (creates/links local user) |

---

## 4. Try It Out

### Prerequisites

- Signed in to the AppFabric Console as a **Tenant Admin** (or **Operator**).
- Active tenant set to **Acme Dev (`acme-dev`)** in the top-bar tenant switcher.
- An OIDC **Client ID** and **Client Secret** from an external IdP (e.g., Google Cloud Console or an Okta dev org).

### Steps

1. In the sidebar, click **IAM → Directory → Identity Providers**.

![Identity Provider catalog in IAM Directory](./assets/social-and-enterprise-sso/01-idp-catalog.png)

> [!NOTE]
![idp catalog](./assets/social-and-enterprise-sso/01-idp-catalog.png)

2. Select **OpenID Connect v1.0** (or **Google** / **SAML v2.0**).
3. Copy the **Redirect URI** displayed at the top of the form (format: `http://localhost:8081/realms/acme-dev/broker/<alias>/endpoint`) and register it as an allowed callback URL in your external IdP.
4. Set **Alias** (for example, `okta-corp` or `google`), paste your **Discovery endpoint** URL (if using generic OIDC) so endpoints populate automatically, and enter the **Client ID** and **Client Secret**.
5. Click **Add**.

![Configure an OIDC Identity Provider](./assets/social-and-enterprise-sso/02-configure-oidc-idp.png)

> [!NOTE]
![configure oidc idp](./assets/social-and-enterprise-sso/02-configure-oidc-idp.png)

6. Open your app's login URL (or the AppFabric sign-in screen for `acme-dev`) and click the new provider button to test end-to-end sign-in.

### Expected result

The external provider appears on the `acme-dev` sign-in screen. Completing authentication at the external IdP redirects back to your app with valid AppFabric tenant tokens, and the user appears in **IAM → Directory → Users**.

---

## 5. Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| External IdP rejects redirect with `redirect_uri_mismatch` | Callback URL in Google/Okta doesn't match AppFabric's **Redirect URI** | Copy the exact **Redirect URI** from **IAM → Directory → Identity Providers → `<alias>`** into the external IdP |
| `User already exists` error on first external login | An existing user has the same email and hasn't been linked | Enable account linking in the `first broker login` flow or match **Alias** / email verification settings |
| SAML assertion rejected with signature error | Wrong IdP signing certificate or Entity ID | Re-import the SAML metadata XML URL under **IAM → Directory → Identity Providers → SAML v2.0** |
| Provider button missing on login screen | Provider is disabled or hidden on login page | Open the provider's **Settings** and ensure **Enabled** is **On** and **Hide on login page** is **Off** |
