import { useEffect, useState, type FormEvent } from "react";
import {
  cancelSubscription,
  fetchComponentUsage,
  fetchComponents,
  fetchTenantSubscriptions,
  fetchTenantUsage,
  upsertSubscription,
  type ComponentAggregateUsage,
  type ComponentCatalogItem,
  type Subscription,
  type TenantUsageSummary,
} from "../api";

type Props = {
  tenants: Array<{ id: string; name: string; slug: string }>;
};

export function SubscriptionsPanel({ tenants }: Props) {
  const [selectedTenantId, setSelectedTenantId] = useState("");
  const [selectedComponent, setSelectedComponent] = useState("iam");
  const [catalog, setCatalog] = useState<ComponentCatalogItem[]>([]);
  const [subs, setSubs] = useState<Subscription[]>([]);
  const [usage, setUsage] = useState<TenantUsageSummary | null>(null);
  const [compUsage, setCompUsage] = useState<ComponentAggregateUsage | null>(null);
  const [plan, setPlan] = useState("free");
  const [isolation, setIsolation] = useState("shared_pool");
  const [overrideMetric, setOverrideMetric] = useState("");
  const [overrideLimit, setOverrideLimit] = useState("");
  const [message, setMessage] = useState("");

  useEffect(() => {
    if (!selectedTenantId && tenants.length > 0) {
      setSelectedTenantId(tenants[0].id);
    }
  }, [tenants, selectedTenantId]);

  async function refreshAll() {
    try {
      const comps = await fetchComponents();
      setCatalog(comps);
      const agg = await fetchComponentUsage(selectedComponent);
      setCompUsage(agg);
      if (selectedTenantId) {
        const [s, u] = await Promise.all([
          fetchTenantSubscriptions(selectedTenantId),
          fetchTenantUsage(selectedTenantId),
        ]);
        setSubs(s);
        setUsage(u);
      }
      setMessage("");
    } catch (err) {
      setMessage(err instanceof Error ? err.message : "Failed to load subscription data");
    }
  }

  useEffect(() => {
    void refreshAll();
  }, [selectedTenantId, selectedComponent]);

  async function handleSave(e: FormEvent) {
    e.preventDefault();
    if (!selectedTenantId) return;
    try {
      const overrides =
        overrideMetric && overrideLimit !== ""
          ? { [overrideMetric]: { limit: Number(overrideLimit) } }
          : undefined;
      await upsertSubscription(selectedTenantId, selectedComponent, {
        plan,
        status: "active",
        isolation_mode: isolation,
        limit_overrides: overrides,
      });
      setOverrideLimit("");
      await refreshAll();
    } catch (err) {
      setMessage(err instanceof Error ? err.message : "Save failed");
    }
  }

  async function handleCancel(component: string) {
    if (!selectedTenantId) return;
    try {
      await cancelSubscription(selectedTenantId, component);
      await refreshAll();
    } catch (err) {
      setMessage(err instanceof Error ? err.message : "Cancel failed");
    }
  }

  const activeCatalogItem = catalog.find((c) => c.id === selectedComponent);
  const availableMetrics = activeCatalogItem ? Object.keys(activeCatalogItem.plans[plan] ?? {}) : [];

  return (
    <>
      <section>
        <h2>Component Subscriptions &amp; Usage</h2>
        {message && <p className="error">{message}</p>}

        <form onSubmit={handleSave}>
          <select
            value={selectedTenantId}
            onChange={(e) => setSelectedTenantId(e.target.value)}
            aria-label="Select tenant"
          >
            {tenants.length === 0 && <option value="">No tenants</option>}
            {tenants.map((t) => (
              <option key={t.id} value={t.id}>
                {t.name} ({t.slug})
              </option>
            ))}
          </select>

          <select
            value={selectedComponent}
            onChange={(e) => {
              setSelectedComponent(e.target.value);
              setOverrideMetric("");
            }}
            aria-label="Select component"
          >
            {(catalog.length > 0 ? catalog : [{ id: "iam", name: "IAM" }]).map((c) => (
              <option key={c.id} value={c.id}>
                {c.name} ({c.id})
              </option>
            ))}
          </select>

          <select value={plan} onChange={(e) => setPlan(e.target.value)} aria-label="Select plan">
            <option value="free">free</option>
            <option value="pro">pro</option>
            <option value="dedicated">dedicated</option>
          </select>

          <select
            value={isolation}
            onChange={(e) => setIsolation(e.target.value)}
            aria-label="Select isolation mode"
          >
            <option value="shared_pool">shared_pool</option>
            <option value="dedicated">dedicated</option>
          </select>

          <select
            value={overrideMetric}
            onChange={(e) => setOverrideMetric(e.target.value)}
            aria-label="Override metric"
          >
            <option value="">No override</option>
            {availableMetrics.map((m) => (
              <option key={m} value={m}>
                {m}
              </option>
            ))}
          </select>

          {overrideMetric && (
            <input
              type="number"
              min={-1}
              value={overrideLimit}
              onChange={(e) => setOverrideLimit(e.target.value)}
              placeholder="Override limit (-1 = unlimited)"
            />
          )}

          <button type="submit" disabled={!selectedTenantId}>
            Subscribe / Update
          </button>
        </form>

        {subs.length > 0 && (
          <table style={{ marginTop: "1rem" }}>
            <thead>
              <tr>
                <th>Component</th>
                <th>Plan</th>
                <th>Status</th>
                <th>Isolation</th>
                <th>Actions</th>
              </tr>
            </thead>
            <tbody>
              {subs.map((s) => (
                <tr key={s.component}>
                  <td>{s.component}</td>
                  <td>{s.plan}</td>
                  <td>{s.status}</td>
                  <td>{s.isolation_mode}</td>
                  <td>
                    {s.status !== "cancelled" && (
                      <button type="button" onClick={() => handleCancel(s.component)}>
                        Cancel
                      </button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}

        {usage && usage.components.length > 0 && (
          <div style={{ marginTop: "1rem" }}>
            <h3>Tenant Usage ({usage.period})</h3>
            {usage.components.map((comp) => (
              <div key={comp.component} className="usage-group">
                <strong>
                  {comp.component} ({comp.plan} · {comp.status})
                </strong>
                {comp.metrics.map((m) => {
                  const pct = m.limit <= 0 ? 0 : Math.min(100, m.percent_used);
                  return (
                    <div key={m.metric} className="usage-row">
                      <div className="usage-meta">
                        <span>{m.metric}</span>
                        <span>
                          {m.current} / {m.limit === -1 ? "∞" : m.limit} {m.unit} ({m.enforcement})
                        </span>
                      </div>
                      <div className="usage-bar">
                        <div className="usage-fill" style={{ width: `${pct}%` }} />
                      </div>
                    </div>
                  );
                })}
              </div>
            ))}
          </div>
        )}
      </section>

      {compUsage && (
        <section>
          <h2>
            Component Usage: {compUsage.component} ({compUsage.period})
          </h2>
          <p className="muted">
            Subscriptions: {compUsage.summary.active_subscriptions} active /{" "}
            {compUsage.summary.total_subscriptions} total
          </p>
          <table>
            <thead>
              <tr>
                <th>Metric</th>
                <th>Total Current</th>
                <th>Unit</th>
                <th>Period</th>
              </tr>
            </thead>
            <tbody>
              {compUsage.summary.metrics.map((m) => (
                <tr key={m.metric}>
                  <td>{m.metric}</td>
                  <td>{m.total_current}</td>
                  <td>{m.unit}</td>
                  <td>{m.period}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      )}
    </>
  );
}
