# User Management & Profiles

## 1. What it does

Create, inspect, verify, and manage user accounts inside each tenant's isolated directory. Tenant Admins control credentials, onboarding required actions, and custom profile attributes without touching application code.

---

## 2. How it works

**Jane** (Acme Corp Admin) is onboarding **Sam** (Developer) into `acme-dev`. Jane creates Sam's user record, sets a temporary password, and enforces password update plus email verification on first sign-in.

```mermaid
flowchart LR
    C["1. Create User<br/>(sam@acme.example)"] --> P["2. Set Temporary Password<br/>(Temporary = On)"]
    P --> R["3. Required Actions<br/>(Update Password + Verify Email)"]
    R --> A["4. First Sign-In<br/>(Active Verified Profile)"]
```

- **Tenant-scoped accounts:** Users created in `acme-dev` do not exist in `acme-prod` unless provisioned there.
- **Required actions:** Enforce onboarding steps (like `Update Password` or `Verify Email`) automatically at login.
- **Custom attributes:** Store metadata such as `department` or `employee_id` on the user profile for downstream JWT mapping.

---

## 3. Key options / reference table

| Field / Tab | Where in Console | Purpose |
|---|---|---|
| **Username & Email** | **IAM → Directory → Users → Add user** | Primary login identifier and contact email |
| **Email verified** | **Users → `<user>` → Details** | Marks whether the user's email address is confirmed |
| **Required user actions** | **Users → `<user>` → Details** | Forces `Update Password`, `Verify Email`, or `Configure OTP` on next login |
| **Credentials (Temporary)** | **Users → `<user>` → Credentials → Set password** | Forces the user to choose a new password after first sign-in |
| **Attributes** | **Users → `<user>` → Attributes** | Key-value profile fields (e.g., `department: engineering`) |
| **Enabled toggle** | **Users → `<user>` → Details** | Immediately disables sign-in without deleting the user |

---

## 4. Try It Out

### Prerequisites

- Signed in to the AppFabric Console as a **Tenant Admin** (or **Operator**).
- Active tenant set to **Acme Dev (`acme-dev`)** in the top-bar tenant switcher.

### Steps

1. In the sidebar, click **IAM → Directory → Users**.

![Users list in IAM Directory](./assets/users-and-profiles/01-users-list.png)

> [!NOTE]
![users list](./assets/users-and-profiles/01-users-list.png)

2. Click **Add user**.
3. Fill in the form:
   - **Username:** `sam`
   - **Email:** `sam@acme.example`
   - **First name:** `Sam`
   - **Last name:** `Developer`
   - **Required user actions:** select `Update Password` and `Verify Email`
4. Click **Create**.

![Create user form in IAM Directory](./assets/users-and-profiles/02-create-user.png)

> [!NOTE]
![create user](./assets/users-and-profiles/02-create-user.png)

5. Open the **Credentials** tab on `sam`, click **Set password**, enter a temporary password, leave **Temporary** switched **On**, and click **Save**.
6. Open the **Attributes** tab, add key `department` with value `engineering`, and click **Save**.

![User credentials and required actions](./assets/users-and-profiles/03-credentials-actions.png)

> [!NOTE]
![credentials actions](./assets/users-and-profiles/03-credentials-actions.png)

### Expected result

`sam` (`sam@acme.example`) appears in **IAM → Directory → Users** with **Enabled** active, a temporary credential set, `Update Password` and `Verify Email` queued, and `department=engineering` saved under **Attributes**.

---

## 5. Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| User cannot sign in with `Account disabled` | **Enabled** toggle is switched off on the user profile | Open **IAM → Directory → Users → `<user>`** and switch **Enabled** to **On** |
| User isn't prompted to change password | **Temporary** was switched **Off** when setting the password | Reset the password under **Credentials** with **Temporary** set to **On**, or add `Update Password` under **Required user actions** |
| `Verify Email` action fails to send mail | Tenant SMTP settings are not configured yet | Configure SMTP under **IAM → Directory → Realm Settings → Email**, or mark **Email verified** manually for dev testing |
| Creating a user returns quota limit error | `iam_users` quota reached `100%` (`hard_block`) | Check **IAM → Usage & Quotas** and upgrade the tenant plan or remove unused test accounts |
