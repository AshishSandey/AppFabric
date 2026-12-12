# Authentication, MFA & Login Security

## 1. What it does

Protect tenant logins with configurable authentication flows, password complexity policies, multi-factor authentication (TOTP and Passkeys/WebAuthn), and automatic brute-force lockout.

---

## 2. How it works

Before launching `acme-prod`, **Jane** (Acme Corp Admin) hardens login security. Every user signing in through the **Browser** flow must pass a 12-character password check, brute-force rate limiting, and a TOTP or Passkey second factor.

```mermaid
flowchart TD
    Start["User starts Browser Login Flow"] --> PW["Password & Policy Check"]
    PW --> BF{"Brute-Force Guard<br/>(Failed attempts < max?)"}
    BF -- "Exceeded" --> Lock["Temporary Lockout<br/>(Login blocked)"]
    BF -- "OK" --> MFA{"TOTP / Passkey<br/>Enrolled?"}
    MFA -- "No" --> Enroll["Prompt MFA Enrollment<br/>(Configure OTP / WebAuthn)"]
    MFA -- "Yes" --> Verify["Verify 2nd Factor"]
    Enroll --> Session["Issue Tenant Session & Tokens"]
    Verify --> Session
```

- **Composable flows:** Bind built-in or custom flows (`Browser`, `Direct Grant`, `First Broker Login`) without modifying app code.
- **Brute-force protection:** Temporarily locks accounts after repeated failed password attempts.
- **Passwordless & MFA:** Support both authenticator apps (TOTP) and hardware/platform Passkeys (WebAuthn).

---

## 3. Key options / reference table

| Security Control | Location in Console | Recommended `acme-prod` Setting |
|---|---|---|
| **Authentication Flows** | **IAM → Directory → Authentication → Flows** | Use **Browser** flow (or duplicate to customize) |
| **Required Actions** | **IAM → Directory → Authentication → Required actions** | Enable `Configure OTP` and `WebAuthn Register` |
| **Password Policy** | **IAM → Directory → Authentication → Policies → Password policy** | `Minimum Length: 12`, `Special Characters: 1`, `Not Username` |
| **Brute-Force Detection** | **IAM → Directory → Realm Settings → Security defenses → Brute force detection** | `Enabled`, `Max login failures: 5`, `Wait increment: 1 minute` |
| **Passkeys (WebAuthn)** | **IAM → Directory → Authentication → Policies → WebAuthn Policy** | Set **RP Entity Name** to `Acme Corp` |

---

## 4. Try It Out

### Prerequisites

- Signed in to the AppFabric Console as a **Tenant Admin** (or **Operator**).
- Active tenant set to **Acme Prod (`acme-prod`)** or **Acme Dev (`acme-dev`)** in the top-bar tenant switcher.

### Steps

1. In the sidebar, open **IAM → Directory → Authentication**.
2. Inspect the **Flows** tab and click **browser** to view the active execution steps (Cookie, Identity Provider Redirector, Forms, Conditional OTP).

![Authentication flows in IAM Directory](./assets/authentication-and-mfa/01-auth-flows.png)

> [!NOTE]
![auth flows](./assets/authentication-and-mfa/01-auth-flows.png)

3. Open the **Policies** tab (under **IAM → Directory → Authentication**) and select **Password policy**.
4. Click **Add policy**, choose **Minimum Length**, set the value to `12`, and click **Save**.

![Password policy configuration](./assets/authentication-and-mfa/02-password-policy.png)

> [!NOTE]
![password policy](./assets/authentication-and-mfa/02-password-policy.png)

5. Open **IAM → Directory → Authentication → Required actions** and ensure **Configure OTP** is enabled.
6. In **IAM → Directory → Users**, select a test user, add **Configure OTP** under **Required user actions**, and click **Save**.
7. Sign in as that test user in an incognito window to complete TOTP enrollment with an authenticator app.

![TOTP MFA enrollment prompt on login](./assets/authentication-and-mfa/03-mfa-enrollment.png)

> [!NOTE]
![mfa enrollment](./assets/authentication-and-mfa/03-mfa-enrollment.png)

### Expected result

New passwords shorter than 12 characters are rejected, and the test user is prompted to scan a TOTP QR code and enter a 6-digit verification code before completing sign-in.

---

## 5. Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| User locked out after testing bad passwords | Brute-force protection triggered temporary lockout | Wait for the lockout window or unlock the user in **IAM → Directory → Users → `<user>` → Sessions / Details** |
| User is not prompted for TOTP at login | `Configure OTP` is disabled in **Required actions** or **Conditional OTP** is set to `Disabled` in the **Browser** flow | Enable `Configure OTP` under **Authentication → Required actions** and set **Conditional OTP** to `Required` or `Conditional` |
| Passkey registration fails on `localhost` | Browser WebAuthn RP ID mismatch | Ensure **WebAuthn Policy → Relying Party ID** matches the domain (e.g., `localhost` for local dev) |
| Password policy changes don't affect existing users | Policies validate when passwords are set or changed | Add `Update Password` to the user's **Required user actions** to force a compliant password |
