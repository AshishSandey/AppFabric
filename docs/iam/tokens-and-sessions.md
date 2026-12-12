# Tokens, Sessions & Security Policies

## What it does

AppFabric IAM gives Tenant Admins fine-grained control over OIDC access and refresh token lifespans, refresh token rotation, and live user sessions. Admins use these controls to balance developer convenience with strict session revocation when a device is lost or compromised.

---

## How it works

```mermaid
flowchart LR
    Login["User Login<br/>(acme-prod)"] --> Tokens["Issued Tokens<br/>(15m Access + Refresh)"]
    Tokens --> Rotate["Refresh Rotation<br/>(New Refresh Token)"]
    Tokens --> Table["Active Session Table<br/>(IAM → Directory → Sessions)"]
    Table --> Revoke["Admin Revocation<br/>(Sign out session)"]
```

In `acme-prod`, **Jane** (Tenant Admin) tightens security by setting access token lifespans to 15 minutes and enabling refresh token rotation so stolen refresh tokens cannot be reused. Later, when **Sam** reports a lost laptop, Jane opens **IAM → Directory → Sessions** and revokes his active session immediately.

- **Short-lived access tokens** limit exposure if a bearer token is intercepted.
- **Refresh token rotation** issues a new refresh token on each `/token` refresh call and invalidates the previous one.
- **Session revocation** terminates SSO state in the tenant realm and blocks future token refreshes for that session.

---

## Key options & reference

| Setting / View | Console Location | Purpose | Recommended Production Value |
|---|---|---|---|
| **Access Token Lifespan** | **IAM → Directory → Realm Settings → Tokens** | How long a bearer access token remains valid | `15 Minutes` (`900` seconds) |
| **SSO Session Idle** | **IAM → Directory → Realm Settings → Sessions** | Inactivity timeout before requiring re-authentication | `30 Minutes` |
| **SSO Session Max** | **IAM → Directory → Realm Settings → Sessions** | Maximum lifetime of an SSO session | `10 Hours` |
| **Revoke Refresh Token** | **IAM → Directory → Realm Settings → Tokens** | Enables single-use refresh token rotation | `On` (Max reuse: `0`) |
| **Active Sessions** | **IAM → Directory → Sessions** | Inspect active users, IP addresses, and connected clients | Revoke suspicious or lost-device sessions |

---

## Try It Out: Tune token lifespans and revoke an active session

### Prerequisites

- Signed into the AppFabric Console as a **Tenant Admin** (such as **Jane**) for `acme-prod`.
- At least one active user session (for example, `sam@acme.example` signed into `acme-web`).

### Steps

1. In the top-bar **Active tenant** selector, choose `acme-prod`.
2. Navigate to **IAM → Directory → Realm Settings** and open the **Tokens** tab.
3. Set **Access Token Lifespan** to `15` **Minutes**.
4. Toggle **Revoke Refresh Token** to **On** (leaving **Refresh Token Max Reuse** at `0`) and click **Save**.

![Configure token lifespans and refresh rotation in Realm Settings](./assets/tokens-and-sessions/01-token-lifespans.png)

5. Navigate to **IAM → Directory → Sessions**.
6. Locate the active session for `sam@acme.example`, open the row action menu (or select the session), and click **Sign out**.

![Inspect and revoke active user sessions](./assets/tokens-and-sessions/02-active-sessions.png)

7. Verify from a terminal that a previously issued refresh token for that session is now rejected by the OIDC token endpoint:

```bash
curl -s -X POST "http://localhost:8081/realms/acme-prod/protocol/openid-connect/token" \
  -H "Content-Type: application/x-www-form-urlencoded" \
  -d "grant_type=refresh_token" \
  -d "client_id=acme-web" \
  -d "refresh_token=<revoked-refresh-token>"
```

> [!NOTE]
![token lifespans](./assets/tokens-and-sessions/01-token-lifespans.png)

![active sessions](./assets/tokens-and-sessions/02-active-sessions.png)

### Expected result

The updated token policy is saved in **Realm Settings**, Sam's session disappears from **IAM → Directory → Sessions**, and the refresh request returns `400 Bad Request` with `"error": "invalid_grant"`.

---

## Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| Refresh requests fail with `invalid_grant` | Refresh token rotation is enabled (`Revoke Refresh Token: On`) and the client replayed an already-used refresh token, or the session was revoked. | Ensure the client stores the newest `refresh_token` from every `/token` response, or prompt the user to re-authenticate. |
| Users are signed out too frequently | **SSO Session Idle** is shorter than the interval between user actions or background token refreshes. | Increase **SSO Session Idle** under **IAM → Directory → Realm Settings → Sessions** (for example, from `15` to `30` minutes). |
| Revoked user still accesses an API briefly | Existing stateless JWT access tokens remain valid until their `exp` timestamp expires. | Keep **Access Token Lifespan** short (5–15 minutes) so revoked sessions lose API access quickly. |
