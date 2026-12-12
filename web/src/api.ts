export type MetricSpec = {
  limit: number;
  unit: string;
  period: string;
  enforcement: string;
};

export type ComponentCatalogItem = {
  id: string;
  name: string;
  isolation_modes: string[];
  plans: Record<string, Record<string, MetricSpec>>;
};

export type EffectiveLimit = {
  limit: number;
  unit: string;
  period: string;
  enforcement: string;
  source: string;
};

export type Subscription = {
  tenant_id: string;
  component: string;
  plan: string;
  status: string;
  isolation_mode: string;
  limit_overrides: Record<string, { limit: number; enforcement?: string }>;
  effective_limits: Record<string, EffectiveLimit>;
  updated_at: string;
};

export type MetricUsage = {
  metric: string;
  unit: string;
  period: string;
  current: number;
  limit: number;
  remaining: number;
  percent_used: number;
  enforcement: string;
  source: string;
};

export type TenantUsageSummary = {
  tenant_id: string;
  period: string;
  components: Array<{
    component: string;
    plan: string;
    status: string;
    isolation_mode: string;
    metrics: MetricUsage[];
  }>;
};

export type ComponentAggregateUsage = {
  component: string;
  period: string;
  summary: {
    total_subscriptions: number;
    active_subscriptions: number;
    by_plan: Record<string, number>;
    by_isolation_mode: Record<string, number>;
    metrics: Array<{
      metric: string;
      unit: string;
      period: string;
      total_current: number;
    }>;
  };
  tenants: Array<{
    tenant_id: string;
    plan: string;
    status: string;
    isolation_mode: string;
    metrics: MetricUsage[];
  }>;
};

export type IsolationMode = "shared_pool" | "dedicated" | "self_hosted";

export type Client = {
  id: string;
  slug: string;
  name: string;
  created_at: string;
};

export type Tenant = {
  id: string;
  client_id?: string;
  slug: string;
  name: string;
  plan: string;
  status: string;
  isolation_mode?: IsolationMode;
  realm_id?: string;
  issuer_url?: string;
  created_at: string;
};

type ApiAuthContext = {
  token: string | null;
  persona: "operator" | "tenant_admin" | "tenant_dev";
  realm: string | null;
  tenantId?: string | null;
};

let apiAuthContext: ApiAuthContext = {
  token: null,
  persona: "operator",
  realm: null,
  tenantId: null,
};

export function setApiAuthContext(next: ApiAuthContext): void {
  apiAuthContext = {
    ...apiAuthContext,
    ...next,
  };
}

export function setApiTenantId(tenantId: string | null): void {
  apiAuthContext = {
    ...apiAuthContext,
    tenantId,
  };
}

export function buildAuthHeaders(extra?: Record<string, string>): Record<string, string> {
  const headers: Record<string, string> = {
    "Content-Type": "application/json",
    "X-Actor-Role": apiAuthContext.persona === "operator" ? "operator" : "tenant",
    ...extra,
  };
  if (apiAuthContext.token) {
    headers["Authorization"] = `Bearer ${apiAuthContext.token}`;
  }
  const activeTenant =
    apiAuthContext.tenantId ||
    (apiAuthContext.realm &&
    apiAuthContext.realm !== "master" &&
    apiAuthContext.realm !== "appfabric"
      ? apiAuthContext.realm
      : null);
  if (activeTenant) {
    headers["X-Tenant-ID"] = activeTenant;
  }
  return headers;
}

export async function fetchClients(): Promise<Client[]> {
  const res = await fetch("/api/v1/clients", { headers: buildAuthHeaders() });
  if (!res.ok) throw new Error("Failed to load clients");
  const data = await res.json();
  return data.clients ?? [];
}

export async function createClient(payload: {
  slug: string;
  name: string;
}): Promise<Client> {
  const res = await fetch("/api/v1/clients", {
    method: "POST",
    headers: buildAuthHeaders(),
    body: JSON.stringify(payload),
  });
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    throw new Error(body.error ?? "Failed to create client");
  }
  return res.json();
}

export async function fetchTenants(clientId?: string): Promise<Tenant[]> {
  const query = clientId ? `?client_id=${encodeURIComponent(clientId)}` : "";
  const res = await fetch(`/api/v1/tenants${query}`, {
    headers: buildAuthHeaders(),
  });
  if (!res.ok) throw new Error("Failed to load tenants");
  const data = await res.json();
  return data.tenants ?? [];
}

export async function createTenant(payload: {
  name: string;
  slug: string;
  client_id?: string;
  plan?: string;
  isolation_mode?: IsolationMode;
}): Promise<Tenant> {
  const res = await fetch("/api/v1/tenants", {
    method: "POST",
    headers: buildAuthHeaders(),
    body: JSON.stringify(payload),
  });
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    throw new Error(body.error ?? "Failed to create tenant");
  }
  return res.json();
}

export async function fetchComponents(): Promise<ComponentCatalogItem[]> {
  const res = await fetch("/api/v1/components", { headers: buildAuthHeaders() });
  if (!res.ok) throw new Error("Failed to load component catalog");
  const data = await res.json();
  return data.components ?? [];
}

export async function fetchTenantSubscriptions(tenantId: string): Promise<Subscription[]> {
  const res = await fetch(`/api/v1/tenants/${tenantId}/subscriptions`, { headers: buildAuthHeaders() });
  if (!res.ok) throw new Error("Failed to load tenant subscriptions");
  const data = await res.json();
  return data.subscriptions ?? [];
}

export async function fetchTenantUsage(tenantId: string): Promise<TenantUsageSummary> {
  const res = await fetch(`/api/v1/tenants/${tenantId}/usage`, { headers: buildAuthHeaders() });
  if (!res.ok) throw new Error("Failed to load tenant usage");
  return res.json();
}

export async function fetchComponentUsage(component: string): Promise<ComponentAggregateUsage> {
  const res = await fetch(`/api/v1/components/${component}/usage`, { headers: buildAuthHeaders() });
  if (!res.ok) throw new Error("Failed to load component usage");
  return res.json();
}

export async function upsertSubscription(
  tenantId: string,
  component: string,
  payload: {
    plan: string;
    status: string;
    isolation_mode: string;
    limit_overrides?: Record<string, { limit: number; enforcement?: string }>;
  }
): Promise<Subscription> {
  const res = await fetch(`/api/v1/tenants/${tenantId}/subscriptions/${component}`, {
    method: "PUT",
    headers: buildAuthHeaders(),
    body: JSON.stringify(payload),
  });
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    throw new Error(body.error ?? "Failed to update subscription");
  }
  return res.json();
}

export async function cancelSubscription(tenantId: string, component: string): Promise<Subscription> {
  const res = await fetch(`/api/v1/tenants/${tenantId}/subscriptions/${component}`, {
    method: "DELETE",
    headers: buildAuthHeaders(),
  });
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    throw new Error(body.error ?? "Failed to cancel subscription");
  }
  return res.json();
}

export type KillBillInvoice = {
  invoiceId: string;
  accountId: string;
  amount: number;
  balance: number;
  currency: string;
  status: string;
  invoiceDate: string;
};

export async function fetchTenantInvoices(tenantId: string): Promise<KillBillInvoice[]> {
  const res = await fetch(`/api/v1/tenants/${tenantId}/invoices`, { headers: buildAuthHeaders() });
  if (res.status === 404) return [];
  if (!res.ok) throw new Error("Failed to load tenant invoices");
  const data = await res.json();
  return data.invoices ?? [];
}

export async function triggerBillingRollup(): Promise<{ synced_tenants: number; records_pushed: number }> {
  const res = await fetch(`/api/v1/billing/rollup`, {
    method: "POST",
    headers: buildAuthHeaders(),
  });
  if (!res.ok) throw new Error("Failed to trigger billing rollup");
  return res.json();
}
