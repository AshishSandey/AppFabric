import { useEffect, useState, type FormEvent } from "react";
import {
  Activity,
  Check,
  Code2,
  Copy,
  ExternalLink,
  Layers,
  Plus,
  ScrollText,
  Settings2,
  ShieldAlert,
  Sparkles,
  Trash2,
  TrendingUp,
} from "lucide-react";
import {
  cancelSubscription,
  fetchComponentUsage,
  fetchTenantUsage,
  upsertSubscription,
  type ComponentAggregateUsage,
  type Tenant,
  type TenantUsageSummary,
} from "../api";
import {
  Alert,
  Badge,
  Button,
  buttonClasses,
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
  EmptyState,
  Input,
  PageHeader,
  ProgressBar,
  Select,
  StatCard,
  Table,
  Tabs,
  Tbody,
  Td,
  Th,
  Thead,
  Tr,
  type TabItem,
} from "../ui";
import type { Persona, ResolvedRegistryEntry } from "./registry";
import { KeycloakAdminEmbed } from "./KeycloakAdminEmbed";

export type ComponentTab =
  | "overview"
  | "admin"
  | "settings"
  | "usage"
  | "developer"
  | "logs";

type Props = {
  entry: ResolvedRegistryEntry;
  persona: Persona;
  selectedTenant?: Tenant;
  activeTab: ComponentTab;
  onChangeTab: (tab: ComponentTab) => void;
  iamSection?: string;
  loadingSubscriptions: boolean;
  onRefresh: () => Promise<void>;
};

export function ComponentWorkspace({
  entry,
  persona,
  selectedTenant,
  activeTab,
  onChangeTab,
  iamSection = "users",
  loadingSubscriptions,
  onRefresh,
}: Props) {
  const [usage, setUsage] = useState<TenantUsageSummary | null>(null);
  const [compUsage, setCompUsage] = useState<ComponentAggregateUsage | null>(null);
  const [loadingData, setLoadingData] = useState(false);
  const [error, setError] = useState("");
  const [successMessage, setSuccessMessage] = useState("");

  const [plan, setPlan] = useState("free");
  const [isolation, setIsolation] = useState("shared_pool");
  const [overrideMetric, setOverrideMetric] = useState("");
  const [overrideLimit, setOverrideLimit] = useState("");

  const [enabling, setEnabling] = useState(false);
  const [saving, setSaving] = useState(false);
  const [cancelling, setCancelling] = useState(false);
  const [upgrading, setUpgrading] = useState(false);
  const [copiedId, setCopiedId] = useState<string | null>(null);

  const subscription = entry.subscription;
  const catalogItem = entry.catalogItem;
  const isEnrolled = entry.isEnrolled;
  const selectedTenantId = selectedTenant?.id ?? "";
  const tenantSlug = selectedTenant?.slug ?? "acme-corp";

  // Sync form defaults when subscription or component changes
  useEffect(() => {
    setPlan(subscription?.plan ?? "free");
    setIsolation(
      subscription?.isolation_mode ??
        catalogItem?.isolation_modes[0] ??
        "shared_pool"
    );
    setOverrideMetric("");
    setOverrideLimit("");
    setSuccessMessage("");
    setError("");
  }, [entry.id, selectedTenantId, subscription?.plan, subscription?.isolation_mode]);

  async function loadWorkspaceData() {
    if (!entry.inCatalog) {
      setUsage(null);
      setCompUsage(null);
      return;
    }

    setLoadingData(true);
    try {
      const promises: Promise<void>[] = [];
      if (selectedTenantId) {
        promises.push(
          fetchTenantUsage(selectedTenantId).then((u) => {
            setUsage(u);
          })
        );
      } else {
        setUsage(null);
      }

      if (persona === "operator") {
        promises.push(
          fetchComponentUsage(entry.id).then((agg) => {
            setCompUsage(agg);
          })
        );
      } else {
        setCompUsage(null);
      }

      await Promise.all(promises);
      setError("");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to load component data");
    } finally {
      setLoadingData(false);
    }
  }

  useEffect(() => {
    void loadWorkspaceData();
  }, [entry.id, entry.inCatalog, selectedTenantId, persona]);

  async function handleEnable() {
    if (!selectedTenantId || !entry.inCatalog) return;
    setEnabling(true);
    setError("");
    setSuccessMessage("");
    try {
      await upsertSubscription(selectedTenantId, entry.id, {
        plan: "free",
        status: "active",
        isolation_mode: catalogItem?.isolation_modes[0] ?? "shared_pool",
      });
      await onRefresh();
      await loadWorkspaceData();
      setSuccessMessage(`Enabled ${entry.name} on the free plan.`);
    } catch (err) {
      setError(err instanceof Error ? err.message : `Failed to enable ${entry.name}`);
    } finally {
      setEnabling(false);
    }
  }

  async function handleSaveSettings(e: FormEvent) {
    e.preventDefault();
    if (!selectedTenantId || !entry.inCatalog) return;
    setSaving(true);
    setError("");
    setSuccessMessage("");
    try {
      const overrides =
        persona === "operator" && overrideMetric && overrideLimit !== ""
          ? { [overrideMetric]: { limit: Number(overrideLimit) } }
          : undefined;

      await upsertSubscription(selectedTenantId, entry.id, {
        plan,
        status: "active",
        isolation_mode: isolation,
        limit_overrides: overrides,
      });
      setOverrideLimit("");
      await onRefresh();
      await loadWorkspaceData();
      setSuccessMessage(`Saved ${entry.name} settings (${plan} · ${isolation}).`);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to update settings");
    } finally {
      setSaving(false);
    }
  }

  async function handleQuickUpgrade(targetPlan: string) {
    if (!selectedTenantId || !subscription) return;
    setUpgrading(true);
    setError("");
    setSuccessMessage("");
    try {
      await upsertSubscription(selectedTenantId, entry.id, {
        plan: targetPlan,
        status: "active",
        isolation_mode: subscription.isolation_mode,
      });
      await onRefresh();
      await loadWorkspaceData();
      setSuccessMessage(`Upgraded ${entry.name} to ${targetPlan} plan.`);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Upgrade failed");
    } finally {
      setUpgrading(false);
    }
  }

  async function handleCancel() {
    if (!selectedTenantId) return;
    setCancelling(true);
    setError("");
    setSuccessMessage("");
    try {
      await cancelSubscription(selectedTenantId, entry.id);
      await onRefresh();
      await loadWorkspaceData();
      setSuccessMessage(`Cancelled ${entry.name} subscription.`);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to cancel subscription");
    } finally {
      setCancelling(false);
    }
  }

  async function handleCopy(id: string, text: string) {
    try {
      await navigator.clipboard.writeText(text);
      setCopiedId(id);
      setTimeout(() => setCopiedId((prev) => (prev === id ? null : prev)), 1500);
    } catch {
      // ignore clipboard errors
    }
  }

  const Icon = entry.icon;
  const availablePlans = catalogItem ? Object.keys(catalogItem.plans) : ["free", "pro", "dedicated"];
  const availableIsolations = catalogItem?.isolation_modes?.length
    ? catalogItem.isolation_modes
    : ["shared_pool", "dedicated"];
  const metricNames = Object.keys(catalogItem?.plans[plan] ?? {});
  const componentUsage = usage?.components.find((c) => c.component === entry.id);
  const iamUsersMetric = componentUsage?.metrics.find((m) => m.metric === "iam_users");

  // Tabs filtered by persona & component
  const tabs: TabItem[] = [
    { id: "overview", label: "Overview" },
    ...(entry.id === "iam" && isEnrolled
      ? [{ id: "admin", label: "Admin Console" }]
      : []),
    ...(persona !== "tenant_dev" ? [{ id: "settings", label: "Settings" }] : []),
    { id: "usage", label: "Usage & Quotas" },
    { id: "developer", label: "Developer" },
    { id: "logs", label: "Logs & Events" },
  ];

  const effectiveTab: ComponentTab =
    persona === "tenant_dev" && activeTab === "settings"
      ? "developer"
      : activeTab === "admin" && (entry.id !== "iam" || !isEnrolled)
        ? "overview"
        : activeTab;

  const oidcIssuer = `http://localhost:8081/realms/${tenantSlug}`;
  const jwksUri = `${oidcIssuer}/protocol/openid-connect/certs`;
  const keycloakRealmAdminUrl = `http://localhost:8081/admin/master/console/#/${tenantSlug}`;
  const resolvedApiEndpoint = entry.apiBasePath.replace("{tenantId}", selectedTenantId || "<tenant-id>");

  const curlSnippet = `curl -s http://localhost:8080${resolvedApiEndpoint} \\
  -H "X-Actor-Role: ${persona}" \\
  -H "Content-Type: application/json"`;

  const cloudEventSnippet = `curl -X POST http://localhost:8080/api/v1/events/ingest \\
  -H "Content-Type: application/cloudevents+json" \\
  -d '{
    "specversion": "1.0",
    "id": "evt-001",
    "source": "appfabric/${entry.id}",
    "type": "${entry.cloudEventType}",
    "subject": "${selectedTenantId || "<tenant-id>"}",
    "data": { "value": 1 }
  }'`;

  return (
    <div className="space-y-6">
      {/* Component Header (omitted on IAM Directory where embedded view provides its own h1) */}
      {!(entry.id === "iam" && effectiveTab === "admin") && (
        <PageHeader
          title={entry.name}
          description={entry.id === "iam" ? undefined : entry.description}
          icon={<Icon className="h-5 w-5" />}
          badges={
            !entry.inCatalog ? (
              <Badge tone="neutral">coming soon</Badge>
            ) : entry.id === "iam" ? undefined : isEnrolled && subscription ? (
              <>
                <Badge tone={subscription.status === "active" ? "success" : "neutral"}>
                  {subscription.status}
                </Badge>
                <Badge tone="indigo">{subscription.plan}</Badge>
                <Badge tone="neutral" className="font-mono">
                  {subscription.isolation_mode}
                </Badge>
              </>
            ) : (
              <Badge tone="neutral">not enrolled</Badge>
            )
          }
        />
      )}

      {error && (
        <Alert
          tone="danger"
          title={`${entry.name} error`}
          action={
            <Button
              variant="secondary"
              size="sm"
              loading={loadingData}
              onClick={() => void loadWorkspaceData()}
            >
              Retry
            </Button>
          }
        >
          {error}
        </Alert>
      )}

      {successMessage && (
        <Alert tone="success" title="Success">
          {successMessage}
        </Alert>
      )}

      {/* Unreleased / Soon preview */}
      {!entry.inCatalog ? (
        <Card>
          <CardContent>
            <EmptyState
              icon={<Sparkles className="h-5 w-5" />}
              title={`${entry.name} is coming soon`}
              description={`${entry.description} This ${entry.group === "suite" ? "suite capability" : "component"} is not yet active in the Phase 0 control plane catalog.`}
            />
          </CardContent>
        </Card>
      ) : !selectedTenantId ? (
        <Card>
          <CardContent>
            <EmptyState
              icon={<Layers className="h-5 w-5" />}
              title="No tenant selected"
              description="Select or create a tenant in the top bar to view or manage this component."
            />
          </CardContent>
        </Card>
      ) : loadingSubscriptions && !subscription ? (
        <div className="space-y-3 py-2" aria-label="Loading component workspace">
          <div className="h-10 w-full animate-pulse rounded-lg bg-slate-100 dark:bg-slate-800/70" />
          <div className="h-36 w-full animate-pulse rounded-xl bg-slate-100 dark:bg-slate-800/70" />
        </div>
      ) : !isEnrolled ? (
        <Card>
          <CardContent>
            <EmptyState
              icon={<Icon className="h-5 w-5" />}
              title={`${entry.name} is not enabled for ${selectedTenant?.name ?? "this tenant"}`}
              description={
                persona === "tenant_dev"
                  ? `Contact your Tenant Admin or Platform Operator to enable ${entry.name} for this workspace.`
                  : `Enroll this tenant in ${entry.name} on the free tier to provision quotas and access developer endpoints.`
              }
              action={
                persona !== "tenant_dev" ? (
                  <Button loading={enabling} onClick={() => void handleEnable()}>
                    <Plus className="h-4 w-4" />
                    Enable {entry.name}
                  </Button>
                ) : undefined
              }
            />
          </CardContent>
        </Card>
      ) : (
        <div className="space-y-6">
          {entry.id !== "iam" && (
            <Tabs
              items={tabs}
              value={effectiveTab}
              onChange={(id) => onChangeTab(id as ComponentTab)}
              ariaLabel={`${entry.name} sections`}
            />
          )}

          {/* ADMIN CONSOLE TAB (IAM only) */}
          {effectiveTab === "admin" && entry.id === "iam" && isEnrolled && (
            <KeycloakAdminEmbed
              tenantSlug={selectedTenant?.slug}
              tenantName={selectedTenant?.name}
              tenantRealmId={selectedTenant?.realm_id}
              tenantIssuerUrl={selectedTenant?.issuer_url}
              persona={persona}
              iamSection={iamSection}
              iamUsersQuota={
                iamUsersMetric
                  ? {
                      current: iamUsersMetric.current,
                      limit: iamUsersMetric.limit,
                      enforcement: iamUsersMetric.enforcement,
                    }
                  : undefined
              }
            />
          )}

          {/* OVERVIEW TAB */}
          {effectiveTab === "overview" && subscription && (
            <div className="space-y-6">
              <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
                <StatCard
                  label="Status"
                  value={subscription.status}
                  hint={`Component: ${entry.id}`}
                  icon={<Activity className="h-4 w-4" />}
                />
                <StatCard
                  label="Plan Tier"
                  value={subscription.plan}
                  hint="Billing & quota tier"
                  icon={<TrendingUp className="h-4 w-4" />}
                />
                <StatCard
                  label="Isolation Mode"
                  value={subscription.isolation_mode}
                  hint="Runtime tenancy"
                  icon={<Layers className="h-4 w-4" />}
                />
                <StatCard
                  label="Effective Metrics"
                  value={Object.keys(subscription.effective_limits).length}
                  hint={`Updated ${new Date(subscription.updated_at).toLocaleDateString()}`}
                  icon={<Settings2 className="h-4 w-4" />}
                />
              </div>

              <div className="grid gap-6 lg:grid-cols-2">
                <Card>
                  <CardHeader>
                    <div>
                      <CardTitle>Subscription Actions</CardTitle>
                      <CardDescription>
                        Manage lifecycle and plan tier for {selectedTenant?.name}.
                      </CardDescription>
                    </div>
                  </CardHeader>
                  <CardContent className="flex flex-wrap items-center gap-3">
                    {persona === "tenant_dev" ? (
                      <p className="text-sm text-slate-500 dark:text-slate-400">
                        Subscription lifecycle changes are managed by Tenant Admins and Operators.
                      </p>
                    ) : (
                      <>
                        {subscription.plan === "free" && availablePlans.includes("pro") && (
                          <Button
                            size="sm"
                            loading={upgrading}
                            onClick={() => void handleQuickUpgrade("pro")}
                          >
                            <TrendingUp className="h-4 w-4" />
                            Upgrade to Pro
                          </Button>
                        )}
                        <Button
                          variant="secondary"
                          size="sm"
                          onClick={() => onChangeTab("settings")}
                        >
                          <Settings2 className="h-4 w-4" />
                          Configure Settings
                        </Button>
                        <Button
                          variant="danger"
                          size="sm"
                          loading={cancelling}
                          onClick={() => void handleCancel()}
                        >
                          <Trash2 className="h-4 w-4" />
                          Cancel Subscription
                        </Button>
                      </>
                    )}
                  </CardContent>
                </Card>

                {entry.id === "iam" && (
                  <Card>
                    <CardHeader>
                      <div>
                        <CardTitle>IAM Tenant Realm</CardTitle>
                        <CardDescription>
                          Isolated identity realm <span className="font-mono">{tenantSlug}</span>
                        </CardDescription>
                      </div>
                    </CardHeader>
                    <CardContent className="space-y-3">
                      <div className="break-all rounded-lg border border-slate-200 bg-slate-50 px-3 py-2 font-mono text-xs text-slate-700 dark:border-slate-800 dark:bg-slate-900 dark:text-slate-300">
                        {oidcIssuer}
                      </div>
                      <div className="flex flex-wrap gap-2">
                        <a
                          href={keycloakRealmAdminUrl}
                          target="_blank"
                          rel="noreferrer"
                          className={buttonClasses({ variant: "secondary", size: "sm" })}
                        >
                          <span>Open IAM Realm Admin</span>
                          <ExternalLink className="h-3.5 w-3.5" />
                        </a>
                        <Button
                          variant="ghost"
                          size="sm"
                          onClick={() => onChangeTab("developer")}
                        >
                          <Code2 className="h-4 w-4" />
                          View OIDC & JWKS
                        </Button>
                      </div>
                    </CardContent>
                  </Card>
                )}
              </div>
            </div>
          )}

          {/* SETTINGS TAB (operator & tenant_admin only) */}
          {effectiveTab === "settings" && persona !== "tenant_dev" && subscription && (
            <div className="space-y-6">
              <Card>
                <CardHeader>
                  <div>
                    <CardTitle>{entry.name} Configuration</CardTitle>
                    <CardDescription>
                      Update plan tier, isolation mode
                      {persona === "operator" ? ", and per-tenant limit overrides." : "."}
                    </CardDescription>
                  </div>
                </CardHeader>
                <CardContent>
                  <form onSubmit={handleSaveSettings} className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
                    <Select
                      label="Plan"
                      value={plan}
                      onChange={(e) => setPlan(e.target.value)}
                    >
                      {availablePlans.map((p) => (
                        <option key={p} value={p}>
                          {p}
                        </option>
                      ))}
                    </Select>

                    <Select
                      label="Isolation Mode"
                      value={isolation}
                      onChange={(e) => setIsolation(e.target.value)}
                    >
                      {availableIsolations.map((mode) => (
                        <option key={mode} value={mode}>
                          {mode}
                        </option>
                      ))}
                    </Select>

                    {persona === "operator" && (
                      <fieldset className="grid gap-4 rounded-lg border border-slate-200 p-3 sm:col-span-2 sm:grid-cols-2 dark:border-slate-800">
                        <legend className="px-1 text-xs font-medium text-slate-600 dark:text-slate-400">
                          Quota Override
                        </legend>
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

                        <Input
                          label="Override Limit"
                          type="number"
                          placeholder="-1 = ∞"
                          value={overrideLimit}
                          onChange={(e) => setOverrideLimit(e.target.value)}
                        />
                      </fieldset>
                    )}

                    <div className="flex items-end sm:col-span-2 lg:col-span-4">
                      <Button type="submit" loading={saving}>
                        Save Changes
                      </Button>
                    </div>
                  </form>
                </CardContent>
              </Card>

              <Card>
                <CardHeader>
                  <div>
                    <CardTitle>Effective Limits</CardTitle>
                    <CardDescription>
                      Active quota limits resolved from plan defaults and operator overrides.
                    </CardDescription>
                  </div>
                </CardHeader>
                <CardContent>
                  <Table>
                    <Thead>
                      <Tr>
                        <Th>Metric</Th>
                        <Th>Limit</Th>
                        <Th>Unit</Th>
                        <Th>Period</Th>
                        <Th>Enforcement</Th>
                        <Th>Source</Th>
                      </Tr>
                    </Thead>
                    <Tbody>
                      {Object.entries(subscription.effective_limits).map(([metric, spec]) => (
                        <Tr key={metric}>
                          <Td className="font-mono text-xs">{metric}</Td>
                          <Td className="tabular-nums font-medium">
                            {spec.limit < 0 ? "Unlimited" : spec.limit}
                          </Td>
                          <Td>{spec.unit}</Td>
                          <Td>{spec.period}</Td>
                          <Td>
                            <Badge
                              tone={
                                spec.enforcement === "hard_block"
                                  ? "danger"
                                  : spec.enforcement === "soft_warn"
                                    ? "warning"
                                    : "neutral"
                              }
                            >
                              {spec.enforcement}
                            </Badge>
                          </Td>
                          <Td>
                            <Badge tone={spec.source === "override" ? "indigo" : "neutral"}>
                              {spec.source}
                            </Badge>
                          </Td>
                        </Tr>
                      ))}
                    </Tbody>
                  </Table>
                </CardContent>
              </Card>
            </div>
          )}

          {/* USAGE & QUOTAS TAB */}
          {effectiveTab === "usage" && (
            <div className="space-y-6">
              <Card>
                <CardHeader>
                  <div>
                    <CardTitle>Tenant Quota & Usage Meters</CardTitle>
                    <CardDescription>
                      Period: {usage?.period ?? "current"} · Tenant: {selectedTenant?.slug}
                    </CardDescription>
                  </div>
                </CardHeader>
                <CardContent className="space-y-4">
                  {loadingData ? (
                    <div className="space-y-3 py-2" aria-label="Loading usage meters">
                      <div className="h-14 w-full animate-pulse rounded-lg bg-slate-100 dark:bg-slate-800/70" />
                      <div className="h-14 w-full animate-pulse rounded-lg bg-slate-100 dark:bg-slate-800/70" />
                    </div>
                  ) : !componentUsage || componentUsage.metrics.length === 0 ? (
                    <EmptyState
                      icon={<ShieldAlert className="h-5 w-5" />}
                      title="No usage recorded yet"
                      description="Meters populate as soon as tenant activity is reported via CloudEvents."
                    />
                  ) : (
                    <div className="space-y-4">
                      {componentUsage.metrics.map((m) => {
                        const unlimited = m.limit < 0;
                        const pct = unlimited || m.limit === 0 ? 0 : Math.min(100, Math.round((m.current / m.limit) * 100));
                        const badgeTone = unlimited
                          ? "neutral"
                          : pct >= 90 && m.enforcement === "hard_block"
                            ? "danger"
                            : pct >= 75
                              ? "warning"
                              : "neutral";
                        return (
                          <div key={m.metric} className="space-y-1.5">
                            <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
                              <span className="font-mono text-slate-600 dark:text-slate-400">
                                {m.metric}
                              </span>
                              <div className="flex items-center gap-2">
                                <span className="tabular-nums text-slate-700 dark:text-slate-300">
                                  {m.current} / {unlimited ? "Unlimited" : m.limit} {m.unit}
                                </span>
                                <Badge tone={badgeTone}>
                                  {unlimited ? "Unlimited" : `${pct}% · ${m.enforcement}`}
                                </Badge>
                              </div>
                            </div>
                            <ProgressBar
                              value={m.current}
                              max={m.limit}
                              enforcement={m.enforcement}
                              aria-label={m.metric}
                            />
                          </div>
                        );
                      })}
                      <div className="flex flex-wrap items-center gap-4 border-t border-slate-100 pt-3 text-xs text-slate-500 dark:border-slate-800 dark:text-slate-400">
                        <span className="inline-flex items-center gap-1.5">
                          <span className="h-2 w-2 rounded-full bg-indigo-600 dark:bg-indigo-500" aria-hidden="true" />
                          Normal &lt;75%
                        </span>
                        <span className="inline-flex items-center gap-1.5">
                          <span className="h-2 w-2 rounded-full bg-amber-500" aria-hidden="true" />
                          Warning 75–89%
                        </span>
                        <span className="inline-flex items-center gap-1.5">
                          <span className="h-2 w-2 rounded-full bg-rose-500" aria-hidden="true" />
                          Critical / Hard Block ≥90%
                        </span>
                      </div>
                    </div>
                  )}
                </CardContent>
              </Card>

              {persona === "operator" && compUsage && (
                <Card>
                  <CardHeader>
                    <div>
                      <CardTitle>
                        Platform Component Rollup: {compUsage.component} ({compUsage.period})
                      </CardTitle>
                      <CardDescription>
                        {compUsage.summary.active_subscriptions} active /{" "}
                        {compUsage.summary.total_subscriptions} total subscriptions across all tenants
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
          )}

          {/* DEVELOPER TAB */}
          {effectiveTab === "developer" && (
            <div className="space-y-6">
              <div className="grid gap-6 lg:grid-cols-2">
                <Card>
                  <CardHeader>
                    <div>
                      <CardTitle>OIDC & Identity Endpoints</CardTitle>
                      <CardDescription>
                        Use these URLs to configure JWT verification for {tenantSlug}.
                      </CardDescription>
                    </div>
                  </CardHeader>
                  <CardContent className="space-y-3">
                    <div>
                      <div className="mb-1 flex items-center justify-between">
                        <span className="text-xs font-medium text-slate-600 dark:text-slate-400">
                          OIDC Issuer
                        </span>
                        <Button
                          variant="ghost"
                          size="sm"
                          onClick={() => void handleCopy("issuer", oidcIssuer)}
                        >
                          {copiedId === "issuer" ? (
                            <Check className="h-3.5 w-3.5 text-emerald-500" />
                          ) : (
                            <Copy className="h-3.5 w-3.5" />
                          )}
                          {copiedId === "issuer" ? "Copied" : "Copy"}
                        </Button>
                      </div>
                      <pre className="whitespace-pre-wrap break-all overflow-x-auto rounded-lg border border-slate-200 bg-slate-50 p-2.5 font-mono text-xs text-slate-800 dark:border-slate-800 dark:bg-slate-900 dark:text-slate-200">
                        {oidcIssuer}
                      </pre>
                    </div>

                    <div>
                      <div className="mb-1 flex items-center justify-between">
                        <span className="text-xs font-medium text-slate-600 dark:text-slate-400">
                          JWKS URI
                        </span>
                        <Button
                          variant="ghost"
                          size="sm"
                          onClick={() => void handleCopy("jwks", jwksUri)}
                        >
                          {copiedId === "jwks" ? (
                            <Check className="h-3.5 w-3.5 text-emerald-500" />
                          ) : (
                            <Copy className="h-3.5 w-3.5" />
                          )}
                          {copiedId === "jwks" ? "Copied" : "Copy"}
                        </Button>
                      </div>
                      <pre className="whitespace-pre-wrap break-all overflow-x-auto rounded-lg border border-slate-200 bg-slate-50 p-2.5 font-mono text-xs text-slate-800 dark:border-slate-800 dark:bg-slate-900 dark:text-slate-200">
                        {jwksUri}
                      </pre>
                    </div>
                  </CardContent>
                </Card>

                <Card>
                  <CardHeader>
                    <div>
                      <CardTitle>Control Plane API Endpoints</CardTitle>
                      <CardDescription>
                        REST endpoints scoped to {entry.name} for tenant {tenantSlug}.
                      </CardDescription>
                    </div>
                  </CardHeader>
                  <CardContent className="space-y-2.5 text-xs">
                    <div className="break-all rounded-lg border border-slate-200 bg-slate-50 p-2.5 dark:border-slate-800 dark:bg-slate-900">
                      <span className="font-semibold text-indigo-600 dark:text-indigo-400">GET</span>{" "}
                      <span className="font-mono text-slate-800 dark:text-slate-200">
                        {resolvedApiEndpoint}
                      </span>
                    </div>
                    <div className="break-all rounded-lg border border-slate-200 bg-slate-50 p-2.5 dark:border-slate-800 dark:bg-slate-900">
                      <span className="font-semibold text-indigo-600 dark:text-indigo-400">GET</span>{" "}
                      <span className="font-mono text-slate-800 dark:text-slate-200">
                        /api/v1/tenants/{selectedTenantId}/usage
                      </span>
                    </div>
                    <div className="break-all rounded-lg border border-slate-200 bg-slate-50 p-2.5 dark:border-slate-800 dark:bg-slate-900">
                      <span className="font-semibold text-emerald-600 dark:text-emerald-400">POST</span>{" "}
                      <span className="font-mono text-slate-800 dark:text-slate-200">
                        /api/v1/events/ingest
                      </span>
                    </div>
                  </CardContent>
                </Card>
              </div>

              <div className="grid gap-6 lg:grid-cols-2">
                <Card>
                  <CardHeader>
                    <div>
                      <CardTitle>Inspect Subscription (cURL)</CardTitle>
                      <CardDescription>Fetch active plan and effective limits.</CardDescription>
                    </div>
                    <Button
                      variant="secondary"
                      size="sm"
                      onClick={() => void handleCopy("curl", curlSnippet)}
                    >
                      {copiedId === "curl" ? (
                        <Check className="h-3.5 w-3.5 text-emerald-500" />
                      ) : (
                        <Copy className="h-3.5 w-3.5" />
                      )}
                      {copiedId === "curl" ? "Copied" : "Copy"}
                    </Button>
                  </CardHeader>
                  <CardContent>
                    <pre className="overflow-x-auto rounded-lg border border-slate-200 bg-slate-50 p-3 font-mono text-xs text-slate-800 dark:border-slate-800 dark:bg-slate-900 dark:text-slate-200">
                      {curlSnippet}
                    </pre>
                  </CardContent>
                </Card>

                <Card>
                  <CardHeader>
                    <div>
                      <CardTitle>Ingest CloudEvent (OpenMeter)</CardTitle>
                      <CardDescription>Report metered usage for {entry.name}.</CardDescription>
                    </div>
                    <Button
                      variant="secondary"
                      size="sm"
                      onClick={() => void handleCopy("cloudevent", cloudEventSnippet)}
                    >
                      {copiedId === "cloudevent" ? (
                        <Check className="h-3.5 w-3.5 text-emerald-500" />
                      ) : (
                        <Copy className="h-3.5 w-3.5" />
                      )}
                      {copiedId === "cloudevent" ? "Copied" : "Copy"}
                    </Button>
                  </CardHeader>
                  <CardContent>
                    <pre className="overflow-x-auto rounded-lg border border-slate-200 bg-slate-50 p-3 font-mono text-xs text-slate-800 dark:border-slate-800 dark:bg-slate-900 dark:text-slate-200">
                      {cloudEventSnippet}
                    </pre>
                  </CardContent>
                </Card>
              </div>
            </div>
          )}

          {/* LOGS & EVENTS TAB */}
          {effectiveTab === "logs" && (
            <Card>
              <CardContent>
                <EmptyState
                  icon={<ScrollText className="h-5 w-5" />}
                  title="CloudEvents & Audit Log Stream"
                  description={`Live event streaming for ${entry.name} (${entry.cloudEventType}) will appear here in Phase 1 once the audit stream endpoint is connected.`}
                />
              </CardContent>
            </Card>
          )}
        </div>
      )}
    </div>
  );
}
