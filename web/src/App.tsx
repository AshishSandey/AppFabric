import { useCallback, useEffect, useMemo, useState, type FormEvent } from "react";
import {
  Activity,
  Building2,
  Code2,
  ExternalLink,
  Layers,
  Plus,
  Search,
  ShieldCheck,
} from "lucide-react";
import {
  buildAuthHeaders,
  createTenant as createTenantApi,
  fetchClients,
  fetchComponents,
  fetchTenants,
  fetchTenantSubscriptions,
  setApiTenantId,
  type Client,
  type ComponentCatalogItem,
  type IsolationMode,
  type Subscription,
  type Tenant,
} from "./api";
import { AUTH_BYPASS, useAuth } from "./auth/AuthContext";
import { AppShell, type NavView } from "./components/AppShell";
import { BillingPanel } from "./components/BillingPanel";
import {
  ComponentWorkspace,
  type ComponentTab,
} from "./components/ComponentWorkspace";
import { LoginPage } from "./components/LoginPage";
import {
  resolveRegistry,
  type Persona,
} from "./components/registry";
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
  Dialog,
  EmptyState,
  Input,
  PageHeader,
  Select,
  StatCard,
  Table,
  Tbody,
  Td,
  Th,
  Thead,
  Tr,
  type BreadcrumbItem,
} from "./ui";

const COMPONENT_TAB_LABELS: Record<ComponentTab, string> = {
  overview: "Overview",
  admin: "Admin Console",
  settings: "Settings",
  usage: "Usage & Quotas",
  developer: "Developer",
  logs: "Logs & Events",
};

const IAM_SECTION_LABELS: Record<string, string> = {
  users: "Users",
  clients: "Clients",
  roles: "Roles",
  groups: "Groups",
  sessions: "Sessions",
  events: "Events",
  "identity-providers": "Identity Providers",
  authentication: "Authentication",
  "realm-settings": "Realm Settings",
};

type Status = {
  service: string;
  version: string;
  status: string;
  started_at: string;
};

export default function App() {
  const { authenticated, loading } = useAuth();

  if (loading) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-slate-50 px-4 text-slate-900 dark:bg-slate-950 dark:text-slate-100">
        <div className="flex flex-col items-center gap-3">
          <div className="h-8 w-8 animate-spin rounded-full border-2 border-indigo-600 border-t-transparent dark:border-indigo-400" />
          <p className="text-sm text-slate-500 dark:text-slate-400">
            Restoring workspace session…
          </p>
        </div>
      </div>
    );
  }

  if (!authenticated && !AUTH_BYPASS) {
    return <LoginPage />;
  }

  return <AuthenticatedApp />;
}

function AuthenticatedApp() {
  const {
    authenticated,
    persona: authPersona,
    username,
    realm: authRealm,
    logout,
    ensureTenantSession,
    setDevPersonaOverride,
  } = useAuth();
  const [previewPersona, setPreviewPersona] = useState<Persona | null>(null);
  const persona = authPersona === "operator" && previewPersona ? previewPersona : authPersona;

  const [activeView, setActiveView] = useState<NavView>(() => {
    const v = new URLSearchParams(window.location.search).get("view");
    if (v === "overview" || v === "tenants" || v === "billing" || v === "component") {
      return v;
    }
    return "overview";
  });
  const [selectedComponentId, setSelectedComponentId] = useState(
    () => new URLSearchParams(window.location.search).get("component") || "iam"
  );
  const [iamSection, setIamSection] = useState(
    () => new URLSearchParams(window.location.search).get("section") || "users"
  );
  const [componentTab, setComponentTab] = useState<ComponentTab>(() => {
    const t = new URLSearchParams(window.location.search).get("tab");
    if (
      t === "overview" ||
      t === "settings" ||
      t === "usage" ||
      t === "developer" ||
      t === "logs" ||
      t === "admin"
    ) {
      return t;
    }
    return persona === "tenant_dev" ? "developer" : "overview";
  });

  const [status, setStatus] = useState<Status | null>(null);
  const [clients, setClients] = useState<Client[]>([]);
  const [tenants, setTenants] = useState<Tenant[]>([]);
  const [selectedTenantId, setSelectedTenantId] = useState("");
  const [search, setSearch] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const [catalog, setCatalog] = useState<ComponentCatalogItem[]>([]);
  const [catalogLoaded, setCatalogLoaded] = useState(false);
  const [subscriptions, setSubscriptions] = useState<Subscription[]>([]);
  const [loadingSubscriptions, setLoadingSubscriptions] = useState(false);

  const [createOpen, setCreateOpen] = useState(false);
  const [name, setName] = useState("");
  const [slug, setSlug] = useState("");
  const [clientId, setClientId] = useState("");
  const [isolationMode, setIsolationMode] = useState<IsolationMode>("shared_pool");
  const [createError, setCreateError] = useState("");
  const [creating, setCreating] = useState(false);

  const loadCatalogAndSubs = useCallback(async (tenantId: string) => {
    setLoadingSubscriptions(true);
    try {
      const comps = await fetchComponents();
      setCatalog(comps);
      setCatalogLoaded(true);
      if (tenantId) {
        const subs = await fetchTenantSubscriptions(tenantId);
        setSubscriptions(subs);
      } else {
        setSubscriptions([]);
      }
    } catch {
      // Keep existing catalog/subs if control plane is offline
    } finally {
      setLoadingSubscriptions(false);
    }
  }, []);

  async function load() {
    setLoading(true);
    try {
      const headers = buildAuthHeaders();
      const [statusRes, list, clientList] = await Promise.all([
        fetch("/api/v1/status", { headers }),
        fetchTenants(),
        fetchClients().catch(() => [] as Client[]),
      ]);
      if (!statusRes.ok) {
        throw new Error("api error");
      }
      setStatus(await statusRes.json());
      setTenants(list);
      setClients(clientList);

      const urlTenantSlug = new URLSearchParams(window.location.search).get("tenant");
      const matchingUrlTenant = urlTenantSlug
        ? list.find((t) => t.slug === urlTenantSlug || t.id === urlTenantSlug)
        : undefined;
      const matchingAuthTenant =
        authRealm && authRealm !== "master" && authRealm !== "appfabric"
          ? list.find((t) => t.slug === authRealm || t.realm_id === authRealm)
          : undefined;
      const nextTenantId =
        selectedTenantId ||
        matchingUrlTenant?.id ||
        matchingAuthTenant?.id ||
        (list.length > 0 ? list[0].id : "");
      if (!selectedTenantId && nextTenantId) {
        setSelectedTenantId(nextTenantId);
      }
      setError("");
      await loadCatalogAndSubs(nextTenantId);
    } catch {
      setError("API unreachable — start the Go control-plane server on :8080");
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    void load();
  }, []);

  useEffect(() => {
    setApiTenantId(selectedTenantId || null);
    if (selectedTenantId) {
      void loadCatalogAndSubs(selectedTenantId);
    } else {
      setSubscriptions([]);
    }
  }, [selectedTenantId, loadCatalogAndSubs]);

  function handleChangePersona(next: Persona) {
    if (AUTH_BYPASS && setDevPersonaOverride) {
      setDevPersonaOverride(next);
    } else if (authPersona === "operator") {
      setPreviewPersona(next === "operator" ? null : next);
    }
    if (activeView === "tenants" && next === "tenant_dev") {
      setActiveView("overview");
    } else if (activeView === "billing" && next === "tenant_dev") {
      setActiveView("overview");
    }
    if (next === "tenant_dev" && componentTab === "settings") {
      setComponentTab("developer");
    }
  }

  function handleSelectComponent(componentId: string) {
    setSelectedComponentId(componentId);
    if (persona === "tenant_dev") {
      setComponentTab("developer");
    }
  }

  async function createTenant(event: FormEvent) {
    event.preventDefault();
    setCreating(true);
    setCreateError("");
    try {
      const created = await createTenantApi({
        name,
        slug,
        ...(clientId ? { client_id: clientId } : {}),
        isolation_mode: isolationMode,
      });
      setName("");
      setSlug("");
      setClientId("");
      setIsolationMode("shared_pool");
      setCreateOpen(false);
      await load();
      setSelectedTenantId(created.id);
    } catch (err: unknown) {
      setCreateError(err instanceof Error ? err.message : "create failed");
    } finally {
      setCreating(false);
    }
  }

  const registryEntries = useMemo(
    () => resolveRegistry(catalog, subscriptions, catalogLoaded),
    [catalog, subscriptions, catalogLoaded]
  );

  const selectedComponentEntry =
    registryEntries.find((e) => e.id === selectedComponentId) ?? registryEntries[0];

  const filteredTenants = tenants.filter(
    (t) =>
      t.name.toLowerCase().includes(search.toLowerCase()) ||
      t.slug.toLowerCase().includes(search.toLowerCase())
  );

  const selectedTenant = tenants.find((t) => t.id === selectedTenantId);
  const activeSubscriptionsCount = subscriptions.filter(
    (s) => s.status !== "cancelled"
  ).length;

  const breadcrumbs = useMemo<BreadcrumbItem[]>(() => {
    if (activeView === "overview") {
      return [{ label: "Overview" }];
    }
    if (activeView === "tenants") {
      return [
        { label: "Overview", onClick: () => setActiveView("overview") },
        { label: "Tenants" },
      ];
    }
    if (activeView === "billing") {
      return [
        { label: "Overview", onClick: () => setActiveView("overview") },
        { label: persona === "operator" ? "Billing & Ops" : "Billing & Usage" },
      ];
    }
    const compName = selectedComponentEntry?.name ?? selectedComponentId;
    const items: BreadcrumbItem[] = [
      { label: "Overview", onClick: () => setActiveView("overview") },
    ];
    if (selectedComponentId === "iam" && componentTab === "admin") {
      items.push({ label: compName, onClick: () => setComponentTab("overview") });
      items.push({ label: "Directory" });
      items.push({ label: IAM_SECTION_LABELS[iamSection] ?? iamSection });
      return items;
    }
    if (componentTab !== "overview") {
      items.push({ label: compName, onClick: () => setComponentTab("overview") });
      items.push({ label: COMPONENT_TAB_LABELS[componentTab] });
      return items;
    }
    items.push({ label: compName });
    return items;
  }, [activeView, persona, selectedComponentEntry?.name, selectedComponentId, componentTab, iamSection]);

  useEffect(() => {
    const url = new URL(window.location.href);
    let changed = false;
    if (selectedTenant && url.searchParams.get("tenant") !== selectedTenant.slug) {
      url.searchParams.set("tenant", selectedTenant.slug);
      changed = true;
    }
    if (url.searchParams.get("view") !== activeView) {
      url.searchParams.set("view", activeView);
      changed = true;
    }
    if (activeView === "component") {
      if (url.searchParams.get("component") !== selectedComponentId) {
        url.searchParams.set("component", selectedComponentId);
        changed = true;
      }
      if (url.searchParams.get("tab") !== componentTab) {
        url.searchParams.set("tab", componentTab);
        changed = true;
      }
      if (selectedComponentId === "iam" && componentTab === "admin") {
        if (url.searchParams.get("section") !== iamSection) {
          url.searchParams.set("section", iamSection);
          changed = true;
        }
      } else if (url.searchParams.has("section")) {
        url.searchParams.delete("section");
        changed = true;
      }
    } else {
      for (const k of ["component", "tab", "section"]) {
        if (url.searchParams.has(k)) {
          url.searchParams.delete(k);
          changed = true;
        }
      }
    }
    if (changed) {
      window.history.replaceState({}, document.title, url.pathname + url.search + url.hash);
    }
  }, [selectedTenant, activeView, selectedComponentId, componentTab, iamSection]);

  useEffect(() => {
    if (!authenticated || !selectedTenant) return;
    if (activeView !== "component" || selectedComponentId !== "iam") return;
    void ensureTenantSession(selectedTenant);
  }, [
    authenticated,
    activeView,
    selectedComponentId,
    selectedTenant?.id,
    selectedTenant?.slug,
    selectedTenant?.realm_id,
    selectedTenant?.issuer_url,
    ensureTenantSession,
  ]);

  return (
    <AppShell
      activeView={activeView}
      onNavigate={setActiveView}
      persona={persona}
      onChangePersona={handleChangePersona}
      showPersonaSwitcher={AUTH_BYPASS || authPersona === "operator"}
      username={username ?? (AUTH_BYPASS ? "dev-operator" : null)}
      onSignOut={authenticated ? () => void logout() : undefined}
      registryEntries={registryEntries}
      selectedComponentId={selectedComponentId}
      onSelectComponent={handleSelectComponent}
      componentTab={componentTab}
      onSelectComponentTab={(tab) => {
        setSelectedComponentId("iam");
        setActiveView("component");
        setComponentTab(tab);
      }}
      iamSection={iamSection}
      onSelectIamSection={(sec) => {
        setIamSection(sec);
        setSelectedComponentId("iam");
        setActiveView("component");
        setComponentTab("admin");
      }}
      tenants={tenants}
      selectedTenantId={selectedTenantId}
      onSelectTenant={setSelectedTenantId}
      apiHealthy={!error && status?.status === "ok"}
      apiStatusLabel={
        error ? "API offline" : status ? `${status.service} · ${status.status}` : "checking…"
      }
      breadcrumbs={breadcrumbs}
    >
      {error && (
        <Alert
          tone="danger"
          title="Control Plane Unreachable"
          className="mb-6"
          action={
            <Button variant="secondary" size="sm" loading={loading} onClick={() => void load()}>
              Retry
            </Button>
          }
        >
          {error}
        </Alert>
      )}

      {activeView === "overview" && persona === "operator" && (
        <div className="space-y-6">
          <PageHeader
            title="Platform Overview"
            description="Multi-tenant control plane, IAM realm provisioning, and usage metering + billing."
          />

          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            <StatCard
              label="Total Tenants"
              value={tenants.length}
              hint="Provisioned realms"
              icon={<Building2 className="h-4 w-4" />}
            />
            <StatCard
              label="Control Plane"
              value={error ? "Offline" : status?.status ?? "…"}
              hint={status?.service ?? "control-plane-api"}
              icon={<Activity className="h-4 w-4" />}
            />
            <StatCard
              label="Active Tenant"
              value={selectedTenant?.slug ?? "None"}
              hint={selectedTenant ? `Plan: ${selectedTenant.plan}` : "Select or create a tenant"}
              icon={<ShieldCheck className="h-4 w-4" />}
            />
            <StatCard
              label="Metering Stack"
              value="OpenMeter"
              hint="CloudEvents + Kill Bill"
              icon={<Layers className="h-4 w-4" />}
            />
          </div>

          <Card>
            <CardHeader>
              <div>
                <CardTitle>Recent Tenants</CardTitle>
                <CardDescription>Click a tenant to switch active context.</CardDescription>
              </div>
              <Button variant="secondary" size="sm" onClick={() => setActiveView("tenants")}>
                View all
              </Button>
            </CardHeader>
            <CardContent>
              {loading && tenants.length === 0 ? (
                <div className="space-y-3 py-2" aria-label="Loading tenants">
                  <div className="h-9 w-full animate-pulse rounded-lg bg-slate-100 dark:bg-slate-800/70" />
                  <div className="h-9 w-full animate-pulse rounded-lg bg-slate-100 dark:bg-slate-800/70" />
                  <div className="h-9 w-full animate-pulse rounded-lg bg-slate-100 dark:bg-slate-800/70" />
                </div>
              ) : tenants.length === 0 ? (
                <EmptyState
                  icon={<Building2 className="h-5 w-5" />}
                  title="No tenants provisioned yet"
                  description="Create your first tenant to provision an isolated IAM realm and default subscription."
                  action={
                    <Button size="sm" onClick={() => setCreateOpen(true)}>
                      <Plus className="h-4 w-4" />
                      Create Tenant
                    </Button>
                  }
                />
              ) : (
                <Table>
                  <Thead>
                    <Tr>
                      <Th>Name</Th>
                      <Th>Slug</Th>
                      <Th>Plan</Th>
                      <Th>Status</Th>
                      <Th>Created</Th>
                    </Tr>
                  </Thead>
                  <Tbody>
                    {tenants.slice(0, 5).map((t) => (
                      <Tr key={t.id}>
                        <Td>
                          <button
                            type="button"
                            onClick={() => setSelectedTenantId(t.id)}
                            className="font-medium text-indigo-600 hover:underline dark:text-indigo-400 cursor-pointer"
                          >
                            {t.name}
                          </button>
                        </Td>
                        <Td className="font-mono text-xs">{t.slug}</Td>
                        <Td>
                          <Badge tone="indigo">{t.plan}</Badge>
                        </Td>
                        <Td>
                          <Badge tone={t.status === "ready" ? "success" : "neutral"}>
                            {t.status}
                          </Badge>
                        </Td>
                        <Td className="text-xs text-slate-500 dark:text-slate-400">
                          {new Date(t.created_at).toLocaleString()}
                        </Td>
                      </Tr>
                    ))}
                  </Tbody>
                </Table>
              )}
            </CardContent>
          </Card>
        </div>
      )}

      {activeView === "overview" && persona !== "operator" && (
        <div className="space-y-6">
          <PageHeader
            title="Workspace Overview"
            description={
              selectedTenant
                ? `${selectedTenant.name} (${selectedTenant.slug}) · ${
                    persona === "tenant_admin" ? "Tenant Administration" : "Developer Quickstart"
                  }`
                : "Select a tenant in the top bar to inspect workspace details."
            }
            actions={
              persona === "tenant_admin" && selectedTenant ? (
                <a
                  href={`http://localhost:8081/admin/master/console/#/${selectedTenant.slug}`}
                  target="_blank"
                  rel="noreferrer"
                  className={buttonClasses({ variant: "secondary", size: "md" })}
                >
                  <span>IAM Realm Admin</span>
                  <ExternalLink className="h-4 w-4" />
                </a>
              ) : undefined
            }
          />

          {!selectedTenant ? (
            <EmptyState
              icon={<Building2 className="h-5 w-5" />}
              title="No tenant selected"
              description="Select a tenant from the top bar or switch to the Operator persona to provision one."
            />
          ) : (
            <>
              <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
                <StatCard
                  label="Workspace"
                  value={selectedTenant.slug}
                  hint={selectedTenant.name}
                  icon={<Building2 className="h-4 w-4" />}
                />
                <StatCard
                  label="Realm Status"
                  value={selectedTenant.status}
                  hint={`Plan: ${selectedTenant.plan}`}
                  icon={<ShieldCheck className="h-4 w-4" />}
                />
                <StatCard
                  label="Enrolled Components"
                  value={activeSubscriptionsCount}
                  hint="Active subscriptions"
                  icon={<Layers className="h-4 w-4" />}
                />
                <StatCard
                  label="Control Plane"
                  value={error ? "Offline" : status?.status ?? "…"}
                  hint={status?.service ?? "control-plane-api"}
                  icon={<Activity className="h-4 w-4" />}
                />
              </div>

              {persona === "tenant_dev" && (
                <Card>
                  <CardHeader>
                    <div>
                      <CardTitle>OIDC & API Quick Reference</CardTitle>
                      <CardDescription>
                        Identity endpoints for authenticating requests against realm{" "}
                        <span className="font-mono">{selectedTenant.slug}</span>.
                      </CardDescription>
                    </div>
                    <Button
                      variant="secondary"
                      size="sm"
                      onClick={() => {
                        setSelectedComponentId("iam");
                        setComponentTab("developer");
                        setActiveView("component");
                      }}
                    >
                      <Code2 className="h-4 w-4" />
                      Open IAM Developer
                    </Button>
                  </CardHeader>
                  <CardContent className="grid gap-3 sm:grid-cols-2">
                    <div className="rounded-lg border border-slate-200 bg-slate-50 p-3 dark:border-slate-800 dark:bg-slate-900">
                      <p className="text-xs font-medium text-slate-500 dark:text-slate-400">
                        OIDC Issuer
                      </p>
                      <p className="mt-1 truncate font-mono text-xs text-slate-800 dark:text-slate-200">
                        http://localhost:8081/realms/{selectedTenant.slug}
                      </p>
                    </div>
                    <div className="rounded-lg border border-slate-200 bg-slate-50 p-3 dark:border-slate-800 dark:bg-slate-900">
                      <p className="text-xs font-medium text-slate-500 dark:text-slate-400">
                        JWKS URI
                      </p>
                      <p className="mt-1 truncate font-mono text-xs text-slate-800 dark:text-slate-200">
                        http://localhost:8081/realms/{selectedTenant.slug}/protocol/openid-connect/certs
                      </p>
                    </div>
                  </CardContent>
                </Card>
              )}

              <Card>
                <CardHeader>
                  <div>
                    <CardTitle>Available Components</CardTitle>
                    <CardDescription>
                      Select a component to inspect quotas, settings, or developer quickstarts.
                    </CardDescription>
                  </div>
                </CardHeader>
                <CardContent>
                  <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
                    {registryEntries
                      .filter((e) => e.group === "components")
                      .map((entry) => {
                        const Icon = entry.icon;
                        return (
                          <button
                            key={entry.id}
                            type="button"
                            onClick={() => {
                              handleSelectComponent(entry.id);
                              setActiveView("component");
                            }}
                            className="flex flex-col items-start gap-2 rounded-xl border border-slate-200 bg-white p-4 text-left transition-colors hover:border-indigo-300 hover:bg-indigo-50/30 dark:border-slate-800 dark:bg-slate-900/60 dark:hover:border-indigo-700 dark:hover:bg-indigo-950/30 cursor-pointer"
                          >
                            <div className="flex w-full items-center justify-between">
                              <Icon className="h-4 w-4 text-indigo-600 dark:text-indigo-400" />
                              {entry.isEnrolled ? (
                                <Badge tone="success">{entry.subscription?.plan}</Badge>
                              ) : entry.badgeType === "enroll" ? (
                                <Badge tone="indigo">Enroll</Badge>
                              ) : (
                                <Badge tone="neutral">Soon</Badge>
                              )}
                            </div>
                            <p className="text-sm font-semibold text-slate-900 dark:text-slate-100">
                              {entry.name}
                            </p>
                            <p className="line-clamp-2 text-xs text-slate-500 dark:text-slate-400">
                              {entry.description}
                            </p>
                          </button>
                        );
                      })}
                  </div>
                </CardContent>
              </Card>
            </>
          )}
        </div>
      )}

      {activeView === "tenants" &&
        (persona === "operator" || persona === "tenant_admin") && (
        <div className="space-y-6">
          <PageHeader
            title="Tenants"
            description="Manage isolated tenant realms and inspect provisioning state."
            actions={
              <Button onClick={() => setCreateOpen(true)}>
                <Plus className="h-4 w-4" />
                New Tenant
              </Button>
            }
          />

          <Card>
            <CardHeader>
              <div className="relative w-full max-w-xs">
                <Search className="pointer-events-none absolute left-3 top-2.5 h-4 w-4 text-slate-400" />
                <Input
                  type="search"
                  aria-label="Filter tenants"
                  placeholder="Filter by name or slug…"
                  autoCapitalize="none"
                  autoCorrect="off"
                  spellCheck={false}
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                  className="pl-9"
                />
              </div>
              <span className="text-xs text-slate-500 dark:text-slate-400 tabular-nums">
                {filteredTenants.length} tenant{filteredTenants.length === 1 ? "" : "s"}
              </span>
            </CardHeader>
            <CardContent>
              {loading && tenants.length === 0 ? (
                <div className="space-y-3 py-2" aria-label="Loading tenants">
                  <div className="h-9 w-full animate-pulse rounded-lg bg-slate-100 dark:bg-slate-800/70" />
                  <div className="h-9 w-full animate-pulse rounded-lg bg-slate-100 dark:bg-slate-800/70" />
                  <div className="h-9 w-full animate-pulse rounded-lg bg-slate-100 dark:bg-slate-800/70" />
                </div>
              ) : filteredTenants.length === 0 ? (
                <EmptyState
                  icon={<Building2 className="h-5 w-5" />}
                  title="No matching tenants"
                  description="Try a different search filter or create a new tenant."
                />
              ) : (
                <Table>
                  <Thead>
                    <Tr>
                      <Th>Name</Th>
                      <Th>Slug</Th>
                      <Th>Realm ID</Th>
                      <Th>Isolation</Th>
                      <Th>Plan</Th>
                      <Th>Status</Th>
                      <Th>Created</Th>
                    </Tr>
                  </Thead>
                  <Tbody>
                    {filteredTenants.map((t) => (
                      <Tr key={t.id}>
                        <Td className="font-medium text-slate-900 dark:text-slate-100">
                          <button
                            type="button"
                            onClick={() => setSelectedTenantId(t.id)}
                            className="font-medium text-indigo-600 hover:underline dark:text-indigo-400 cursor-pointer"
                          >
                            {t.name}
                          </button>
                        </Td>
                        <Td className="font-mono text-xs">{t.slug}</Td>
                        <Td className="font-mono text-xs text-slate-500 dark:text-slate-400">
                          {t.realm_id ?? t.slug}
                        </Td>
                        <Td>
                          <Badge tone="neutral">
                            {t.isolation_mode ?? "shared_pool"}
                          </Badge>
                        </Td>
                        <Td>
                          <Badge tone="indigo">{t.plan}</Badge>
                        </Td>
                        <Td>
                          <Badge tone={t.status === "ready" ? "success" : "neutral"}>
                            {t.status}
                          </Badge>
                        </Td>
                        <Td className="text-xs text-slate-500 dark:text-slate-400">
                          {new Date(t.created_at).toLocaleString()}
                        </Td>
                      </Tr>
                    ))}
                  </Tbody>
                </Table>
              )}
            </CardContent>
          </Card>
        </div>
      )}

      {activeView === "billing" && persona !== "tenant_dev" && (
        <div className="space-y-6">
          <PageHeader
            title={persona === "operator" ? "Billing & Ops" : "Billing & Usage"}
            description={
              persona === "operator"
                ? "Kill Bill ledger invoices and cross-tenant billing rollup operations."
                : "Kill Bill ledger invoices and cross-component quota consumption."
            }
          />
          <BillingPanel selectedTenantId={selectedTenantId} persona={persona} />
        </div>
      )}

      {activeView === "component" && selectedComponentEntry && (
        <ComponentWorkspace
          entry={selectedComponentEntry}
          persona={persona}
          selectedTenant={selectedTenant}
          activeTab={componentTab}
          onChangeTab={setComponentTab}
          iamSection={iamSection}
          loadingSubscriptions={loadingSubscriptions}
          onRefresh={() => loadCatalogAndSubs(selectedTenantId)}
        />
      )}

      <Dialog
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        title="Create Tenant"
        description="Provisions an isolated IAM realm and enrolls the default free subscription."
      >
        <form onSubmit={createTenant} className="space-y-4">
          {createError && <Alert tone="danger">{createError}</Alert>}
          <Input
            label="Tenant Name"
            placeholder="Acme Corporation"
            value={name}
            onChange={(e) => setName(e.target.value)}
            required
          />
          <Input
            label="Slug"
            placeholder="acme-corp"
            hint="Lowercase alphanumeric and hyphens (3-40 chars)"
            autoCapitalize="none"
            autoCorrect="off"
            spellCheck={false}
            minLength={3}
            maxLength={40}
            pattern="^[a-z0-9][a-z0-9-]{1,38}[a-z0-9]$"
            value={slug}
            onChange={(e) => setSlug(e.target.value)}
            required
          />
          {clients.length > 0 && (
            <Select
              label="Client (optional)"
              value={clientId}
              onChange={(e) => setClientId(e.target.value)}
            >
              <option value="">Unassigned (bootstrap)</option>
              {clients.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name} ({c.slug})
                </option>
              ))}
            </Select>
          )}
          <Select
            label="Isolation Mode"
            value={isolationMode}
            onChange={(e) => setIsolationMode(e.target.value as IsolationMode)}
          >
            <option value="shared_pool">Shared Pool (shared_pool)</option>
            <option value="dedicated">Dedicated (dedicated)</option>
            <option value="self_hosted">Self-Hosted (self_hosted)</option>
          </Select>
          <div className="flex justify-end gap-2 pt-2">
            <Button type="button" variant="secondary" onClick={() => setCreateOpen(false)}>
              Cancel
            </Button>
            <Button type="submit" loading={creating}>
              Create Tenant
            </Button>
          </div>
        </form>
      </Dialog>
    </AppShell>
  );
}
