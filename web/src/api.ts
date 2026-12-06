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

const OPERATOR_HEADERS = {
  "Content-Type": "application/json",
  "X-Actor-Role": "operator",
};

export async function fetchComponents(): Promise<ComponentCatalogItem[]> {
  const res = await fetch("/api/v1/components", { headers: OPERATOR_HEADERS });
  if (!res.ok) throw new Error("Failed to load component catalog");
  const data = await res.json();
  return data.components ?? [];
}

export async function fetchTenantSubscriptions(tenantId: string): Promise<Subscription[]> {
  const res = await fetch(`/api/v1/tenants/${tenantId}/subscriptions`, { headers: OPERATOR_HEADERS });
  if (!res.ok) throw new Error("Failed to load tenant subscriptions");
  const data = await res.json();
  return data.subscriptions ?? [];
}

export async function fetchTenantUsage(tenantId: string): Promise<TenantUsageSummary> {
  const res = await fetch(`/api/v1/tenants/${tenantId}/usage`, { headers: OPERATOR_HEADERS });
  if (!res.ok) throw new Error("Failed to load tenant usage");
  return res.json();
}

export async function fetchComponentUsage(component: string): Promise<ComponentAggregateUsage> {
  const res = await fetch(`/api/v1/components/${component}/usage`, { headers: OPERATOR_HEADERS });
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
    headers: OPERATOR_HEADERS,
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
    headers: OPERATOR_HEADERS,
  });
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    throw new Error(body.error ?? "Failed to cancel subscription");
  }
  return res.json();
}
