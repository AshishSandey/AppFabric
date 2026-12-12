import { useEffect, useState, type FormEvent } from "react";
import { Layers, Receipt, ShieldAlert, Trash2 } from "lucide-react";
import {
  cancelSubscription,
  fetchComponentUsage,
  fetchComponents,
  fetchTenantInvoices,
  fetchTenantSubscriptions,
  fetchTenantUsage,
  upsertSubscription,
  type ComponentAggregateUsage,
  type ComponentCatalogItem,
  type KillBillInvoice,
  type Subscription,
  type TenantUsageSummary,
} from "../api";
import {
  Alert,
  Badge,
  Button,
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
  EmptyState,
  Input,
  ProgressBar,
  Select,
  Table,
  Tbody,
  Td,
  Th,
  Thead,
  Tr,
} from "../ui";

type Props = {
  selectedTenantId: string;
  section: "subscriptions" | "billing";
};

export function SubscriptionsPanel({ selectedTenantId, section }: Props) {
  const [selectedComponent, setSelectedComponent] = useState("iam");
  const [catalog, setCatalog] = useState<ComponentCatalogItem[]>([]);
  const [subs, setSubs] = useState<Subscription[]>([]);
  const [usage, setUsage] = useState<TenantUsageSummary | null>(null);
  const [invoices, setInvoices] = useState<KillBillInvoice[]>([]);
  const [compUsage, setCompUsage] = useState<ComponentAggregateUsage | null>(null);
  const [plan, setPlan] = useState("free");
  const [isolation, setIsolation] = useState("shared_pool");
  const [overrideMetric, setOverrideMetric] = useState("");
  const [overrideLimit, setOverrideLimit] = useState("");
  const [message, setMessage] = useState("");
  const [successMessage, setSuccessMessage] = useState("");
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [cancellingComponent, setCancellingComponent] = useState<string | null>(null);

  async function refreshAll() {
    setLoading(true);
    try {
      const comps = await fetchComponents();
      setCatalog(comps);
      const agg = await fetchComponentUsage(selectedComponent);
      setCompUsage(agg);
      if (selectedTenantId) {
        const [s, u, inv] = await Promise.all([
          fetchTenantSubscriptions(selectedTenantId),
          fetchTenantUsage(selectedTenantId),
          fetchTenantInvoices(selectedTenantId),
        ]);
        setSubs(s);
        setUsage(u);
        setInvoices(inv);
      } else {
        setSubs([]);
        setUsage(null);
        setInvoices([]);
      }
      setMessage("");
    } catch (err) {
      setMessage(err instanceof Error ? err.message : "Failed to load subscription data");
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    setSuccessMessage("");
    void refreshAll();
  }, [selectedTenantId, selectedComponent]);

  async function handleSave(e: FormEvent) {
    e.preventDefault();
    if (!selectedTenantId) return;
    setSaving(true);
    setSuccessMessage("");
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
      setSuccessMessage(`Saved ${selectedComponent} subscription (${plan}).`);
    } catch (err) {
      setMessage(err instanceof Error ? err.message : "Save failed");
    } finally {
      setSaving(false);
    }
  }

  async function handleCancel(component: string) {
    if (!selectedTenantId) return;
    setCancellingComponent(component);
    setSuccessMessage("");
    try {
      await cancelSubscription(selectedTenantId, component);
      await refreshAll();
      setSuccessMessage(`Cancelled ${component} subscription.`);
    } catch (err) {
      setMessage(err instanceof Error ? err.message : "Cancel failed");
    } finally {
      setCancellingComponent(null);
    }
  }

  const activeCatalogItem = catalog.find((c) => c.id === selectedComponent);
  const metricNames = Object.keys(activeCatalogItem?.plans[plan] ?? {});

  if (section === "billing") {
    return (
      <div className="space-y-6">
        <Alert tone="info" title="Phase 0 Sandbox Mode">
          Kill Bill is configured for sandbox/test PSP mode until entity formation (Legal-green).
        </Alert>

        {message && (
          <Alert
            tone="danger"
            title="Billing error"
            action={
              <Button variant="secondary" size="sm" loading={loading} onClick={() => void refreshAll()}>
                Retry
              </Button>
            }
          >
            {message}
          </Alert>
        )}

        <Card>
          <CardHeader>
            <div>
              <CardTitle>Invoices (Kill Bill)</CardTitle>
              <CardDescription>
                {selectedTenantId
                  ? `Showing invoices for tenant ${selectedTenantId}`
                  : "Select a tenant in the top bar to view invoices"}
              </CardDescription>
            </div>
          </CardHeader>
          <CardContent>
            {loading && selectedTenantId ? (
              <div className="space-y-3 py-2" aria-label="Loading invoices">
                <div className="h-9 w-full animate-pulse rounded-lg bg-slate-100 dark:bg-slate-800/70" />
                <div className="h-9 w-full animate-pulse rounded-lg bg-slate-100 dark:bg-slate-800/70" />
              </div>
            ) : !selectedTenantId || invoices.length === 0 ? (
              <EmptyState
                icon={<Receipt className="h-5 w-5" />}
                title="No invoices recorded yet"
                description="Invoices appear here once usage rollups or paid subscriptions are generated in Kill Bill."
              />
            ) : (
              <Table>
                <Thead>
                  <Tr>
                    <Th>Invoice ID</Th>
                    <Th>Status</Th>
                    <Th>Amount</Th>
                    <Th>Balance</Th>
                    <Th>Date</Th>
                  </Tr>
                </Thead>
                <Tbody>
                  {invoices.map((inv) => (
                    <Tr key={inv.invoiceId}>
                      <Td className="font-mono text-xs">{inv.invoiceId}</Td>
                      <Td>
                        <Badge tone={inv.status === "COMMITTED" ? "success" : "neutral"}>
                          {inv.status}
                        </Badge>
                      </Td>
                      <Td className="tabular-nums">
                        {inv.amount} {inv.currency}
                      </Td>
                      <Td className="tabular-nums">
                        {inv.balance} {inv.currency}
                      </Td>
                      <Td className="text-xs text-slate-500 dark:text-slate-400">{inv.invoiceDate}</Td>
                    </Tr>
                  ))}
                </Tbody>
              </Table>
            )}
          </CardContent>
        </Card>
      </div>
    );
  }

  return (
    <div className="space-y-6">
      {message && (
        <Alert
          tone="danger"
          title="Subscription error"
          action={
            <Button variant="secondary" size="sm" loading={loading} onClick={() => void refreshAll()}>
              Retry
            </Button>
          }
        >
          {message}
        </Alert>
      )}

      {successMessage && (
        <Alert tone="success" title="Subscription updated">
          {successMessage}
        </Alert>
      )}

      {!selectedTenantId ? (
        <EmptyState
          icon={<Layers className="h-5 w-5" />}
          title="No tenant selected"
          description="Create a tenant or select one from the top bar to manage component subscriptions and quotas."
        />
      ) : (
        <>
          <Card>
            <CardHeader>
              <div>
                <CardTitle>Configure Component Subscription</CardTitle>
                <CardDescription>
                  Assign plan tiers, isolation modes, and optional per-tenant limit overrides.
                </CardDescription>
              </div>
            </CardHeader>
            <CardContent>
              <form onSubmit={handleSave} className="grid gap-4 sm:grid-cols-2 lg:grid-cols-5">
                <Select
                  label="Component"
                  value={selectedComponent}
                  onChange={(e) => setSelectedComponent(e.target.value)}
                >
                  {(catalog.length > 0
                    ? catalog
                    : [{ id: "iam" }, { id: "database" }, { id: "storage" }, { id: "events" }]
                  ).map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.id}
                    </option>
                  ))}
                </Select>

                <Select label="Plan" value={plan} onChange={(e) => setPlan(e.target.value)}>
                  <option value="free">free</option>
                  <option value="pro">pro</option>
                  <option value="dedicated">dedicated</option>
                </Select>

                <Select
                  label="Isolation Mode"
                  value={isolation}
                  onChange={(e) => setIsolation(e.target.value)}
                >
                  <option value="shared_pool">shared_pool</option>
                  <option value="dedicated">dedicated</option>
                </Select>

                <Select
                  label="Override Metric"
                  value={overrideMetric}
                  onChange={(e) => setOverrideMetric(e.target.value)}
                >
                  <option value="">None</option>
                  {metricNames.map((m) => (
                    <option key={m} value={m}>
                      {m}
                    </option>
                  ))}
                </Select>

                <div className="flex items-end gap-2">
                  <div className="flex-1">
                    <Input
                      label="Override Limit"
                      type="number"
                      placeholder="-1 = ∞"
                      value={overrideLimit}
                      onChange={(e) => setOverrideLimit(e.target.value)}
                    />
                  </div>
                  <Button type="submit" loading={saving}>
                    Save
                  </Button>
                </div>
              </form>
            </CardContent>
          </Card>

          <div className="grid gap-6 lg:grid-cols-2">
            <Card>
              <CardHeader>
                <div>
                  <CardTitle>Active Subscriptions</CardTitle>
                  <CardDescription>Enrolled components for the selected tenant.</CardDescription>
                </div>
              </CardHeader>
              <CardContent>
                {loading ? (
                  <div className="space-y-3 py-2" aria-label="Loading subscriptions">
                    <div className="h-9 w-full animate-pulse rounded-lg bg-slate-100 dark:bg-slate-800/70" />
                    <div className="h-9 w-full animate-pulse rounded-lg bg-slate-100 dark:bg-slate-800/70" />
                  </div>
                ) : subs.length === 0 ? (
                  <EmptyState
                    icon={<Layers className="h-5 w-5" />}
                    title="No subscriptions yet"
                    description="Save a component configuration above to enroll this tenant."
                  />
                ) : (
                  <Table>
                    <Thead>
                      <Tr>
                        <Th>Component</Th>
                        <Th>Plan</Th>
                        <Th>Isolation</Th>
                        <Th>Status</Th>
                        <Th className="text-right">Action</Th>
                      </Tr>
                    </Thead>
                    <Tbody>
                      {subs.map((s) => (
                        <Tr key={s.component}>
                          <Td className="font-medium text-slate-900 dark:text-slate-100">
                            {s.component}
                          </Td>
                          <Td>
                            <Badge tone="indigo">{s.plan}</Badge>
                          </Td>
                          <Td className="font-mono text-xs">{s.isolation_mode}</Td>
                          <Td>
                            <Badge tone={s.status === "active" ? "success" : "neutral"}>
                              {s.status}
                            </Badge>
                          </Td>
                          <Td className="text-right">
                            {s.status !== "cancelled" && (
                              <Button
                                variant="ghost"
                                size="sm"
                                loading={cancellingComponent === s.component}
                                onClick={() => handleCancel(s.component)}
                              >
                                <Trash2 className="h-3.5 w-3.5 text-rose-500" />
                                Cancel
                              </Button>
                            )}
                          </Td>
                        </Tr>
                      ))}
                    </Tbody>
                  </Table>
                )}
              </CardContent>
            </Card>

            <Card>
              <CardHeader>
                <div>
                  <CardTitle>Quota & Usage Meters</CardTitle>
                  <CardDescription>
                    Period: {usage?.period ?? "current"}
                  </CardDescription>
                </div>
              </CardHeader>
              <CardContent className="space-y-4">
                {loading ? (
                  <div className="space-y-3 py-2" aria-label="Loading usage meters">
                    <div className="h-14 w-full animate-pulse rounded-lg bg-slate-100 dark:bg-slate-800/70" />
                    <div className="h-14 w-full animate-pulse rounded-lg bg-slate-100 dark:bg-slate-800/70" />
                  </div>
                ) : !usage || usage.components.length === 0 ? (
                  <EmptyState
                    icon={<ShieldAlert className="h-5 w-5" />}
                    title="No usage recorded"
                    description="Meters populate as soon as tenant activity is reported."
                  />
                ) : (
                  usage.components.map((comp) => (
                    <div
                      key={comp.component}
                      className="rounded-lg border border-slate-100 p-3.5 dark:border-slate-800"
                    >
                      <div className="mb-2 flex items-center justify-between">
                        <span className="text-xs font-semibold uppercase tracking-wider text-slate-700 dark:text-slate-300">
                          {comp.component}
                        </span>
                        <Badge tone="indigo">{comp.plan}</Badge>
                      </div>
                      <div className="space-y-3">
                        {comp.metrics.map((m) => (
                          <div key={m.metric} className="space-y-1.5">
                            <div className="flex items-center justify-between text-xs">
                              <span className="font-mono text-slate-600 dark:text-slate-400">
                                {m.metric}
                              </span>
                              <span className="tabular-nums text-slate-700 dark:text-slate-300">
                                {m.current} / {m.limit < 0 ? "Unlimited" : m.limit} {m.unit}
                              </span>
                            </div>
                            <ProgressBar
                              value={m.current}
                              max={m.limit}
                              enforcement={m.enforcement}
                              aria-label={m.metric}
                            />
                          </div>
                        ))}
                      </div>
                    </div>
                  ))
                )}
              </CardContent>
            </Card>
          </div>
        </>
      )}

      {compUsage && (
        <Card>
          <CardHeader>
            <div>
              <CardTitle>
                Platform Component Rollup: {compUsage.component} ({compUsage.period})
              </CardTitle>
              <CardDescription>
                {compUsage.summary.active_subscriptions} active /{" "}
                {compUsage.summary.total_subscriptions} total subscriptions
              </CardDescription>
            </div>
          </CardHeader>
          <CardContent>
            <Table>
              <Thead>
                <Tr>
                  <Th>Metric</Th>
                  <Th>Total Current</Th>
                  <Th>Unit</Th>
                  <Th>Period</Th>
                </Tr>
              </Thead>
              <Tbody>
                {compUsage.summary.metrics.map((m) => (
                  <Tr key={m.metric}>
                    <Td className="font-mono text-xs">{m.metric}</Td>
                    <Td className="tabular-nums font-medium">{m.total_current}</Td>
                    <Td>{m.unit}</Td>
                    <Td>{m.period}</Td>
                  </Tr>
                ))}
              </Tbody>
            </Table>
          </CardContent>
        </Card>
      )}
    </div>
  );
}
