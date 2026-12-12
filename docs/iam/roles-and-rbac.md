# Roles, Groups & Access Control (RBAC)

## What it does

AppFabric IAM lets Tenant Admins define realm-wide and application-specific roles, organize users into hierarchical groups, and project role claims into OIDC JWTs. Engineering teams use this to enforce least-privilege access across APIs without hardcoding user permissions in application code.

---

## How it works

```mermaid
flowchart LR
    U["User<br/>(sam@acme.example)"] --> G["Group<br/>(engineering)"]
    G --> RR["Realm Role<br/>(billing-viewer)"]
    G --> CR["Client Role<br/>(acme-api:read)"]
    RR --> JWT["Access / ID Token<br/>(realm_access.roles)"]
    CR --> JWT
```

**Acme Corp** has two isolated environments: `acme-dev` and `acme-prod`. **Jane** (Tenant Admin) creates a `billing-viewer` role in `acme-dev` and assigns it to the `engineering` group. When **Sam** (Developer) joins `engineering` and signs into `acme-web`, his OIDC access token automatically includes `billing-viewer` so `acme-api` can authorize read-only billing requests.

- **Realm roles** apply across the entire tenant realm (for example, `billing-viewer` or `org-admin`).
- **Client roles** are scoped to a single registered OIDC client (for example, `acme-api:read`).
- **Groups** bundle roles together so new team members inherit permissions as soon as they join.

---

## Key options & reference

| Concept | Console Location | Scope | JWT Claim Path |
|---|---|---|---|
| **Realm Role** | **IAM → Directory → Roles** | Tenant-wide | `realm_access.roles` |
| **Client Role** | **IAM → Directory → Clients → \<client\> → Roles** | Single OIDC client | `resource_access.<client_id>.roles` |
| **Composite Role** | **IAM → Directory → Roles → \<role\> → Associated roles** | Combines realm or client roles | Expands into both claim arrays |
| **Group** | **IAM → Directory → Groups** | Collection of users + role mappings | Inherited by all group members |
| **Role Mapper** | **IAM → Directory → Clients → \<client\> → Client scopes** | Controls claim inclusion in tokens | Custom or default `roles` scope |

> [!NOTE]
> Per AppFabric's current authorization milestone, control-plane `client_id` scoping is metadata-only. Application RBAC is evaluated natively inside each tenant realm's issued OIDC tokens.

---

## Try It Out: Create a role, map it to a group, and verify the JWT

### Prerequisites

- Signed into the AppFabric Console as a **Tenant Admin** (such as **Jane**) for `acme-dev`.
- At least one active user (such as `sam@acme.example`) and one OIDC client (`acme-web`) in `acme-dev`.

### Steps

1. In the top-bar **Active tenant** selector, choose `acme-dev`.
2. Navigate to **IAM → Directory → Roles** and click **Create role**.
3. Enter **Role name** `billing-viewer` and **Description** `Read-only access to Acme billing endpoints`, then click **Save**.

![Create a realm role in IAM Directory Roles](./assets/roles-and-rbac/01-create-role.png)

4. Navigate to **IAM → Directory → Groups** and click **Create group**.
5. Name the group `engineering` and click **Create**.
6. Open the `engineering` group, select the **Role mapping** tab, click **Assign role**, filter by `billing-viewer`, and click **Assign**.

![Map billing-viewer role to engineering group](./assets/roles-and-rbac/02-group-role-mapping.png)

7. Open the **Members** tab in `engineering`, click **Add member**, select `sam@acme.example`, and click **Add**.
8. Sign in as `sam@acme.example` through `acme-web` (or exchange a test token) and inspect the decoded access token payload:

```json
{
  "sub": "f8b2c1a0-...",
  "preferred_username": "sam@acme.example",
  "realm_access": {
    "roles": ["billing-viewer"]
  }
}
```

> [!NOTE]
![create role](./assets/roles-and-rbac/01-create-role.png)

![group role mapping](./assets/roles-and-rbac/02-group-role-mapping.png)

### Expected result

`billing-viewer` appears under **IAM → Directory → Roles**, is attached to the `engineering` group, and is present in `realm_access.roles` inside Sam's access token.

---

## Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| Role is missing from the access token | The `roles` client scope is not assigned to the OIDC client, or the mapper is disabled. | Open **IAM → Directory → Clients → \<client\> → Client scopes** and verify the `roles` scope is attached as **Default**. |
| User did not inherit group permissions | User was added to a subgroup without inheriting parent roles, or token was issued before the group change. | Confirm the role is mapped on the group in **IAM → Directory → Groups**, then have the user sign out and sign back in to mint a fresh token. |
| API rejects token despite valid realm role | API is checking `resource_access.<client_id>.roles` instead of `realm_access.roles`. | Either create a client role under **IAM → Directory → Clients → \<client\> → Roles** or update the API middleware to read `realm_access.roles`. |
