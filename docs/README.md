# AppFabric IAM Documentation — Developer Adoption & Topic Map

**AppFabric IAM** gives your applications production-ready authentication, enterprise SSO, RBAC, and multi-tenant identity out of the box. Every guide is organized around a capability you can adopt immediately, follows **Acme Corp** (**Sam**, Developer, and **Jane**, Admin) across `acme-dev` and `acme-prod`, uses **Mermaid diagrams** instead of prose walls, and ends with a hands-on **Try It Out** activity with Console screenshots.

---

## 1. Documentation Layout

All customer-facing guides live under `docs/iam/` and are ordered by how a developer evaluates and integrates an IAM platform:

```text
docs/
├── README.md                              # Developer adoption map & topic matrix
└── iam/
    ├── quickstart.md                      # 1. Add login to your app in 5 minutes (OIDC + PKCE S256)
    ├── users-and-profiles.md              # 2. User lifecycle, credentials, verification & attributes
    ├── authentication-and-mfa.md          # 3. Passwords, TOTP/Passkey MFA & brute-force protection
    ├── social-and-enterprise-sso.md       # 4. Social login (Google/GitHub) & B2B SSO (Okta/Entra)
    ├── apps-and-m2m-clients.md            # 5. SPAs (PKCE), APIs & M2M client_credentials + mappers
    ├── roles-and-rbac.md                  # 6. Realm/client roles, groups & JWT role claims
    ├── tokens-and-sessions.md             # 7. Token lifetimes, refresh rotation & session revocation
    ├── multi-tenancy-and-sso.md           # 8. Isolated tenant realms, tenant switching & isolation modes
    ├── audit-events-and-quotas.md         # 9. Audit events, user quotas & OIDC/Control Plane API reference
    └── assets/                            # Captured Console screenshots per topic
        └── <topic>/<step>.png
```

---

## 2. Developer Adoption Journey (Acme Corp Story Flow)

**Sam** (Acme Corp Developer) needs to ship login for `acme-web` and secure `acme-api`, while **Jane** (Acme Corp Admin) manages enterprise SSO, MFA, and multi-tenant environments (`acme-dev` and `acme-prod`).

```mermaid
flowchart LR
    Q["1. Quickstart<br/>(Add OIDC login in 5m)"] --> U["2. Users & Profiles<br/>(Create & verify users)"]
    U --> A["3. Auth & MFA<br/>(Enforce TOTP & Passkeys)"]
    A --> S["4. Social & B2B SSO<br/>(Connect Google / Okta)"]
    S --> C["5. Apps & M2M<br/>(SPA PKCE + API M2M)"]
    C --> R["6. Roles & RBAC<br/>(Map roles into JWTs)"]
    R --> T["7. Tokens & Sessions<br/>(Rotate & revoke tokens)"]
    T --> M["8. Multi-Tenancy<br/>(Isolate acme-dev / prod)"]
    M --> E["9. Audit & Quotas<br/>(Track events & usage)"]
```

---

## 3. Complete Topic Matrix

Every topic maps directly to live AppFabric IAM capabilities and Console surfaces.

| # | Capability & Guide | What You Build / Configure | Acme Corp Story Beat | Mermaid Diagram | Hands-On **Try It Out** & Screenshots (`./assets/...`) |
|---|---|---|---|---|---|
| 1 | **Quickstart: Add Login to Your App in 5 Minutes**<br>`D:\AppFabric\docs\iam\quickstart.md` | Register an OIDC app (`PKCE S256`), sign in a user, and inspect the ID & access tokens. | Sam registers `acme-web` in `acme-dev`, signs in as a test user, and decodes the JWT. | `sequenceDiagram`: App → Authorize (`PKCE S256`) → Login → Token Exchange → Verified JWT | Create an OIDC client in **IAM → Directory → Clients**, sign in, and inspect the issued token.<br>• `./assets/quickstart/01-create-oidc-client.png`<br>• `./assets/quickstart/02-login-screen.png`<br>• `./assets/quickstart/03-decoded-token.png` |
| 2 | **User Management & Profiles**<br>`D:\AppFabric\docs\iam\users-and-profiles.md` | User lifecycle, temporary/permanent credentials, email verification, required actions, and custom attributes (`IAM → Directory → Users`). | Jane invites Sam, requires a password update + email verification on first login, and adds a `department` attribute. | `flowchart LR`: Create User → Set Credentials → Required Actions → Active Profile | Add `sam@acme.example` in **IAM → Directory → Users → Add user**, set a temporary password, and add an attribute.<br>• `./assets/users-and-profiles/01-users-list.png`<br>• `./assets/users-and-profiles/02-create-user.png`<br>• `./assets/users-and-profiles/03-credentials-actions.png` |
| 3 | **Authentication, MFA & Login Security**<br>`D:\AppFabric\docs\iam\authentication-and-mfa.md` | Password policies, TOTP / Passkey (WebAuthn) MFA, brute-force lockout, and login flows (`IAM → Directory → Authentication`). | Jane enforces a 12-character password policy, brute-force detection, and TOTP MFA for `acme-prod`. | `flowchart TD`: Login Flow → Password Check → Brute-Force Guard → Conditional TOTP/Passkey → Session | Configure password policy and inspect **Browser** flow bindings in **IAM → Directory → Authentication**.<br>• `./assets/authentication-and-mfa/01-auth-flows.png`<br>• `./assets/authentication-and-mfa/02-password-policy.png`<br>• `./assets/authentication-and-mfa/03-mfa-enrollment.png` |
| 4 | **Social Login & Enterprise SSO (OIDC / SAML)**<br>`D:\AppFabric\docs\iam\social-and-enterprise-sso.md` | Add Google/GitHub social login or customer Okta/Microsoft Entra SAML/OIDC IdPs (`IAM → Directory → Identity Providers`). | Sam enables Google login for self-serve users while Jane connects Acme's corporate Okta IdP via OIDC/SAML. | `sequenceDiagram`: App → AppFabric Login → External IdP (Google / Okta) → First-Broker Link → App Token | Add an OIDC/SAML provider in **IAM → Directory → Identity Providers** and copy the Redirect URI.<br>• `./assets/social-and-enterprise-sso/01-idp-catalog.png`<br>• `./assets/social-and-enterprise-sso/02-configure-oidc-idp.png` |
| 5 | **Single-Page Apps, APIs & Machine-to-Machine (M2M) Auth**<br>`D:\AppFabric\docs\iam\apps-and-m2m-clients.md` | Public PKCE apps vs Confidential M2M `client_credentials`, Redirect URIs, Web Origins, Scopes & JWT Mappers (`IAM → Directory → Clients`). | Sam configures `acme-web` (public PKCE) and `acme-worker` (confidential M2M) with custom `org_id` JWT claims. | `flowchart LR`: SPA (`PKCE S256`) + Worker (`client_credentials`) → Scopes & Mappers → Tailored JWT | Create a confidential M2M client in **IAM → Directory → Clients** and fetch a token via `client_credentials`.<br>• `./assets/apps-and-m2m-clients/01-public-vs-confidential.png`<br>• `./assets/apps-and-m2m-clients/02-m2m-credentials.png`<br>• `./assets/apps-and-m2m-clients/03-jwt-mappers.png` |
| 6 | **Roles, Groups & Access Control (RBAC)**<br>`D:\AppFabric\docs\iam\roles-and-rbac.md` | Realm & client roles, hierarchical groups, and mapping roles into JWT claims (`IAM → Directory → Roles` & `Groups`). | Jane creates an `engineering` group with a `billing-viewer` role so new developers inherit API permissions automatically. | `flowchart LR`: User (`Sam`) → Group (`engineering`) → Realm/Client Role → `roles` JWT Claim | Create a role in **IAM → Directory → Roles**, attach it to a group in **Groups**, and verify the JWT claim.<br>• `./assets/roles-and-rbac/01-create-role.png`<br>• `./assets/roles-and-rbac/02-group-role-mapping.png` |
| 7 | **Tokens, Sessions & Security Policies**<br>`D:\AppFabric\docs\iam\tokens-and-sessions.md` | Access/refresh token lifetimes, refresh token rotation, active session inspection & revocation, and realm security (`IAM → Directory → Sessions` & `Realm Settings`). | Jane sets 15-minute access tokens, enables refresh rotation, and revokes a compromised session for Sam. | `flowchart LR`: Issued Tokens → Refresh Rotation → Active Session Table → Admin Revocation | Tune token lifespans in **IAM → Directory → Realm Settings** and revoke an active session in **Sessions**.<br>• `./assets/tokens-and-sessions/01-token-lifespans.png`<br>• `./assets/tokens-and-sessions/02-active-sessions.png` |
| 8 | **Multi-Tenant Identity & Deployment Modes**<br>`D:\AppFabric\docs\iam\multi-tenancy-and-sso.md` | Isolated tenant realms, client → tenant switching, and `shared_pool` vs `dedicated` vs `self_hosted` deployment modes. | Jane switches seamlessly between `acme-dev` (`shared_pool`) and `acme-prod` (`dedicated`) with one SSO login. | `sequenceDiagram`: Home SSO → Tenant Switcher → Scoped Tenant Realm (`acme-dev` / `acme-prod`) → Isolated Users | Switch tenants in the top-bar **Tenant Switcher** and inspect isolation modes in **IAM → Settings**.<br>• `./assets/multi-tenancy-and-sso/01-tenant-switcher.png`<br>• `./assets/multi-tenancy-and-sso/02-isolation-modes.png` |
| 9 | **Audit Logs, Events & Usage**<br>`D:\AppFabric\docs\iam\audit-events-and-quotas.md` | Login & admin audit events (`IAM → Directory → Events`), user quotas (`IAM → Usage & Quotas`), and OIDC/Control Plane API reference (`IAM → Developer`). | Jane audits failed logins in `acme-prod`, checks the `iam_users` quota meter, and Sam wires JWKS verification. | `flowchart TD`: Auth / Admin Action → Directory Events + Usage Meter (`<75%` / `75–89%` / `≥90% hard_block`) | Inspect login events in **IAM → Directory → Events**, view `iam_users` in **Usage & Quotas**, and copy JWKS from **Developer**.<br>• `./assets/audit-events-and-quotas/01-directory-events.png`<br>• `./assets/audit-events-and-quotas/02-usage-quotas.png`<br>• `./assets/audit-events-and-quotas/03-developer-oidc.png` |

---

## 4. Coming Soon / Planned (Not Yet Live)

To keep documentation strictly grounded in what AppFabric IAM ships today, the following items are marked as **Planned** and excluded from current how-to guides:

| Capability | Current Status |
|---|---|
| **Live Webhook / Audit Log Streaming (`IAM → Logs & Events`)** | Currently a Phase 1 placeholder in the Console (`Logs & Events` tab). Real-time webhook delivery and external log streaming will be documented once live. |
| **Fine-Grained Authorization Engine (Policy / Resource Server)** | Deferred to the dedicated Authorization milestone; RBAC via realm/client roles and groups is live today. |
| **Control-Plane `client_id` Authorization Enforcement** | Per ADR `0006`, `client_id` scoping on control-plane APIs is metadata-only in this phase until the Authorization layer ships. |
| **Adjacent Suite Capabilities** | `Rules`, `Flags`, `Workflows`, and `Notifications` are marked **Soon** in the Console catalog and excluded from IAM docs. |
