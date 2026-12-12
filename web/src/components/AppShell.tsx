import { useEffect, useState, type ReactNode } from "react";
import {
  Activity,
  Building2,
  ChevronDown,
  ChevronRight,
  ExternalLink,
  LayoutDashboard,
  LogOut,
  Menu,
  Moon,
  Receipt,
  Sun,
  X,
} from "lucide-react";
import { Badge, Breadcrumb, Button, Select, useTheme, type BreadcrumbItem } from "../ui";
import {
  PERSONA_LABELS,
  type Persona,
  type ResolvedRegistryEntry,
} from "./registry";
import type { ComponentTab } from "./ComponentWorkspace";

export type NavView = "overview" | "tenants" | "billing" | "component";

type Props = {
  activeView: NavView;
  onNavigate: (view: NavView) => void;
  persona: Persona;
  onChangePersona: (persona: Persona) => void;
  showPersonaSwitcher?: boolean;
  username?: string | null;
  onSignOut?: () => void;
  registryEntries: ResolvedRegistryEntry[];
  selectedComponentId: string;
  onSelectComponent: (componentId: string) => void;
  componentTab?: ComponentTab;
  onSelectComponentTab?: (tab: ComponentTab) => void;
  iamSection?: string;
  onSelectIamSection?: (section: string) => void;
  tenants: Array<{ id: string; name: string; slug: string }>;
  selectedTenantId: string;
  onSelectTenant: (id: string) => void;
  apiHealthy: boolean;
  apiStatusLabel: string;
  breadcrumbs?: BreadcrumbItem[];
  children: ReactNode;
};

type NavItem = {
  id: Exclude<NavView, "component">;
  label: string;
  icon: typeof LayoutDashboard;
};

function getPrimaryNavItems(persona: Persona): {
  groupLabel: string;
  items: NavItem[];
} {
  if (persona === "operator") {
    return {
      groupLabel: "Platform",
      items: [
        { id: "overview", label: "Overview", icon: LayoutDashboard },
        { id: "tenants", label: "Tenants", icon: Building2 },
        { id: "billing", label: "Billing & Ops", icon: Receipt },
      ],
    };
  }
  if (persona === "tenant_admin") {
    return {
      groupLabel: "Workspace",
      items: [
        { id: "overview", label: "Overview", icon: LayoutDashboard },
        { id: "tenants", label: "Tenants", icon: Building2 },
        { id: "billing", label: "Billing & Usage", icon: Receipt },
      ],
    };
  }
  return {
    groupLabel: "Workspace",
    items: [{ id: "overview", label: "Overview", icon: LayoutDashboard }],
  };
}

const IAM_APPFABRIC_VIEWS: Array<{
  id: Exclude<ComponentTab, "admin">;
  label: string;
  hideForDev?: boolean;
}> = [
  { id: "overview", label: "Overview" },
  { id: "settings", label: "Settings", hideForDev: true },
  { id: "usage", label: "Usage & Quotas" },
  { id: "developer", label: "Developer" },
  { id: "logs", label: "Logs & Events" },
];

const IAM_SUBMENUS: Array<{ id: string; label: string; adminOnly?: boolean }> = [
  { id: "users", label: "Users" },
  { id: "clients", label: "Clients" },
  { id: "roles", label: "Roles" },
  { id: "groups", label: "Groups" },
  { id: "sessions", label: "Sessions" },
  { id: "events", label: "Events" },
  { id: "identity-providers", label: "Identity Providers", adminOnly: true },
  { id: "authentication", label: "Authentication", adminOnly: true },
  { id: "realm-settings", label: "Realm Settings", adminOnly: true },
];

export function AppShell({
  activeView,
  onNavigate,
  persona,
  onChangePersona,
  showPersonaSwitcher = false,
  username,
  onSignOut,
  registryEntries,
  selectedComponentId,
  onSelectComponent,
  componentTab = "overview",
  onSelectComponentTab,
  iamSection = "users",
  onSelectIamSection,
  tenants,
  selectedTenantId,
  onSelectTenant,
  apiHealthy,
  apiStatusLabel,
  breadcrumbs = [],
  children,
}: Props) {
  const { theme, toggleTheme } = useTheme();
  const [mobileOpen, setMobileOpen] = useState(false);
  const [directoryOpen, setDirectoryOpen] = useState(true);

  const initials = (username || "Account")
    .split(/[\s._-]+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((part) => part[0]?.toUpperCase() ?? "")
    .join("") || "AC";

  useEffect(() => {
    if (!mobileOpen) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setMobileOpen(false);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [mobileOpen]);

  const primaryGroup = getPrimaryNavItems(persona);
  const componentItems = registryEntries.filter((e) => e.group === "components");
  const suiteItems = registryEntries.filter((e) => e.group === "suite");

  function renderRegistryGroup(title: string, items: ResolvedRegistryEntry[]) {
    return (
      <div className="mt-5">
        <p className="px-3 text-[11px] font-medium uppercase tracking-wider text-slate-500 dark:text-slate-400">
          {title}
        </p>
        <div className="mt-1.5 flex flex-col gap-0.5">
          {items.map((entry) => {
            const Icon = entry.icon;
            const active =
              activeView === "component" && selectedComponentId === entry.id;
            const showIamSubmenu =
              entry.id === "iam" &&
              active &&
              entry.badgeType === null &&
              (Boolean(onSelectIamSection) || Boolean(onSelectComponentTab));
            return (
              <div key={entry.id} className="flex flex-col">
                <button
                  type="button"
                  aria-current={active ? "page" : undefined}
                  onClick={() => {
                    onSelectComponent(entry.id);
                    onNavigate("component");
                    setMobileOpen(false);
                  }}
                  className={`flex items-center justify-between gap-2 rounded-lg px-3 py-1.5 text-sm font-medium transition-colors cursor-pointer ${
                    active
                      ? "bg-indigo-50 text-indigo-700 dark:bg-indigo-950/60 dark:text-indigo-300"
                      : "text-slate-600 hover:bg-slate-100 hover:text-slate-900 dark:text-slate-400 dark:hover:bg-slate-800/70 dark:hover:text-slate-100"
                  }`}
                >
                  <span className="flex items-center gap-2.5 truncate">
                    <Icon className="h-4 w-4 shrink-0" />
                    <span className="truncate">{entry.name}</span>
                  </span>
                  {entry.badgeType === "soon" && (
                    <Badge tone="neutral" className="px-1.5 py-0 text-[10px]">
                      Soon
                    </Badge>
                  )}
                  {entry.badgeType === "enroll" && (
                    <Badge tone="indigo" className="px-1.5 py-0 text-[10px]">
                      Enroll
                    </Badge>
                  )}
                </button>
                {showIamSubmenu && (
                  <div className="ml-4 mt-1 flex flex-col gap-0.5 border-l border-slate-200 pl-2.5 dark:border-slate-800">
                    {IAM_APPFABRIC_VIEWS.filter(
                      (item) => !item.hideForDev || persona !== "tenant_dev"
                    ).map((item) => {
                      const itemActive = componentTab === item.id;
                      return (
                        <button
                          key={item.id}
                          type="button"
                          aria-current={itemActive ? "page" : undefined}
                          onClick={() => {
                            onSelectComponentTab?.(item.id);
                            setMobileOpen(false);
                          }}
                          className={`rounded-md border-l-2 px-2.5 py-1 text-left text-xs font-medium transition-colors cursor-pointer ${
                            itemActive
                              ? "border-indigo-600 bg-indigo-50/80 text-indigo-700 dark:border-indigo-400 dark:bg-indigo-950/50 dark:text-indigo-300"
                              : "border-transparent text-slate-500 hover:bg-slate-100 hover:text-slate-900 dark:text-slate-400 dark:hover:bg-slate-800/70 dark:hover:text-slate-100"
                          }`}
                        >
                          {item.label}
                        </button>
                      );
                    })}
                    <button
                      type="button"
                      aria-expanded={directoryOpen}
                      aria-controls="iam-directory-nav"
                      onClick={() => setDirectoryOpen((prev) => !prev)}
                      className="mt-2 flex w-full items-center justify-between rounded-md px-2.5 py-1 text-[10px] font-semibold uppercase tracking-wider text-slate-500 transition-colors hover:bg-slate-100 hover:text-slate-900 dark:text-slate-400 dark:hover:bg-slate-800/70 dark:hover:text-slate-100 cursor-pointer"
                    >
                      <span>Directory</span>
                      <ChevronRight
                        aria-hidden="true"
                        className={`h-3 w-3 transition-transform ${directoryOpen ? "rotate-90" : ""}`}
                      />
                    </button>
                    <div
                      id="iam-directory-nav"
                      hidden={!directoryOpen}
                      className={directoryOpen ? "mt-0.5 flex flex-col gap-0.5" : undefined}
                    >
                      {IAM_SUBMENUS.filter(
                        (sub) => !sub.adminOnly || persona !== "tenant_dev"
                      ).map((sub) => {
                        const subActive =
                          componentTab === "admin" && iamSection === sub.id;
                        return (
                          <button
                            key={sub.id}
                            type="button"
                            aria-current={subActive ? "page" : undefined}
                            onClick={() => {
                              onSelectIamSection?.(sub.id);
                              setMobileOpen(false);
                            }}
                            className={`rounded-md border-l-2 px-2.5 py-1 text-left text-xs font-medium transition-colors cursor-pointer ${
                              subActive
                                ? "border-indigo-600 bg-indigo-50/80 text-indigo-700 dark:border-indigo-400 dark:bg-indigo-950/50 dark:text-indigo-300"
                                : "border-transparent text-slate-500 hover:bg-slate-100 hover:text-slate-900 dark:text-slate-400 dark:hover:bg-slate-800/70 dark:hover:text-slate-100"
                            }`}
                          >
                            {sub.label}
                          </button>
                        );
                      })}
                    </div>
                  </div>
                )}
              </div>
            );
          })}
        </div>
      </div>
    );
  }

  const sidebarContent = (
    <div className="flex h-full flex-col justify-between overflow-y-auto p-4">
      <div>
        <div className="flex items-center gap-2.5 px-2 py-1.5">
          <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-indigo-600 text-xs font-bold text-white shadow-xs dark:bg-indigo-500">
            AF
          </div>
          <div>
            <p className="text-sm font-semibold tracking-tight text-slate-900 dark:text-slate-100">
              AppFabric
            </p>
            <p className="text-[11px] text-slate-500 dark:text-slate-400">
              {PERSONA_LABELS[persona]}
            </p>
          </div>
        </div>

        <nav className="mt-5" aria-label="Primary">
          <p className="px-3 text-[11px] font-medium uppercase tracking-wider text-slate-500 dark:text-slate-400">
            {primaryGroup.groupLabel}
          </p>
          <div className="mt-1.5 flex flex-col gap-0.5">
            {primaryGroup.items.map(({ id, label, icon: Icon }) => {
              const active = activeView === id;
              return (
                <button
                  key={id}
                  type="button"
                  aria-current={active ? "page" : undefined}
                  onClick={() => {
                    onNavigate(id);
                    setMobileOpen(false);
                  }}
                  className={`flex items-center gap-2.5 rounded-lg px-3 py-2 text-sm font-medium transition-colors cursor-pointer ${
                    active
                      ? "bg-indigo-50 text-indigo-700 dark:bg-indigo-950/60 dark:text-indigo-300"
                      : "text-slate-600 hover:bg-slate-100 hover:text-slate-900 dark:text-slate-400 dark:hover:bg-slate-800/70 dark:hover:text-slate-100"
                  }`}
                >
                  <Icon className="h-4 w-4 shrink-0" />
                  <span>{label}</span>
                </button>
              );
            })}
          </div>

          {renderRegistryGroup("Components", componentItems)}
          {renderRegistryGroup("Suite", suiteItems)}
        </nav>
      </div>

      <div className="mt-6 border-t border-slate-200 pt-4 dark:border-slate-800">
        <div role="status" className="mb-3 px-1">
          <Badge tone={apiHealthy ? "success" : "danger"} className="w-full justify-start py-1">
            <Activity className="h-3 w-3 shrink-0" aria-hidden="true" />
            <span className="truncate">{apiStatusLabel}</span>
          </Badge>
        </div>
        <p className="px-3 text-[11px] font-medium uppercase tracking-wider text-slate-500 dark:text-slate-400">
          External
        </p>
        <div className="mt-2 flex flex-col gap-1">
          <a
            href="http://localhost:8080/docs"
            target="_blank"
            rel="noreferrer"
            className="flex items-center justify-between rounded-lg px-3 py-1.5 text-xs text-slate-600 hover:bg-slate-100 hover:text-slate-900 dark:text-slate-400 dark:hover:bg-slate-800/70 dark:hover:text-slate-100"
          >
            <span>API Docs (Swagger)</span>
            <ExternalLink className="h-3.5 w-3.5" />
          </a>
          {persona === "operator" && (
            <a
              href="http://localhost:8081/admin/"
              target="_blank"
              rel="noreferrer"
              className="flex items-center justify-between rounded-lg px-3 py-1.5 text-xs text-slate-600 hover:bg-slate-100 hover:text-slate-900 dark:text-slate-400 dark:hover:bg-slate-800/70 dark:hover:text-slate-100"
            >
              <span>IAM Admin</span>
              <ExternalLink className="h-3.5 w-3.5" />
            </a>
          )}
        </div>
      </div>
    </div>
  );

  return (
    <div className="flex min-h-screen bg-slate-50 text-slate-900 dark:bg-slate-950 dark:text-slate-100">
      <a
        href="#main-content"
        className="sr-only focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-50 focus:rounded-lg focus:bg-indigo-600 focus:px-3 focus:py-2 focus:text-sm focus:font-medium focus:text-white focus:shadow-lg"
      >
        Skip to main content
      </a>

      {/* Desktop Sidebar */}
      <aside
        aria-label="Sidebar"
        className="hidden w-60 shrink-0 border-r border-slate-200 bg-white lg:block dark:border-slate-800 dark:bg-slate-900/70"
      >
        <div className="sticky top-0 h-screen">{sidebarContent}</div>
      </aside>

      {/* Mobile Drawer */}
      {mobileOpen && (
        <div
          className="fixed inset-0 z-40 flex bg-slate-950/50 lg:hidden"
          onClick={() => setMobileOpen(false)}
        >
          <aside
            role="dialog"
            aria-modal="true"
            aria-label="Navigation"
            className="h-full w-64 overflow-y-auto border-r border-slate-200 bg-white dark:border-slate-800 dark:bg-slate-900"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex justify-end p-2">
              <button
                type="button"
                aria-label="Close navigation"
                onClick={() => setMobileOpen(false)}
                className="rounded-lg p-1.5 text-slate-500 hover:bg-slate-100 dark:hover:bg-slate-800"
              >
                <X className="h-4 w-4" />
              </button>
            </div>
            {sidebarContent}
          </aside>
        </div>
      )}

      {/* Main Content Area */}
      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-30 flex h-14 items-center justify-between gap-3 border-b border-slate-200 bg-white/85 px-4 backdrop-blur-md sm:px-6 dark:border-slate-800 dark:bg-slate-950/85">
          <div className="flex min-w-0 flex-1 items-center gap-3">
            <button
              type="button"
              onClick={() => setMobileOpen(true)}
              aria-label="Open navigation"
              className="shrink-0 rounded-lg p-1.5 text-slate-600 hover:bg-slate-100 lg:hidden dark:text-slate-400 dark:hover:bg-slate-800"
            >
              <Menu className="h-5 w-5" />
            </button>
            {breadcrumbs.length > 0 && <Breadcrumb items={breadcrumbs} />}
            <div className="w-40 shrink-0 sm:w-56">
              <Select
                aria-label="Active tenant"
                value={selectedTenantId}
                onChange={(e) => onSelectTenant(e.target.value)}
              >
                {tenants.length === 0 ? (
                  <option value="">No tenants yet</option>
                ) : (
                  tenants.map((t) => (
                    <option key={t.id} value={t.id}>
                      {t.name} ({t.slug})
                    </option>
                  ))
                )}
              </Select>
            </div>
          </div>

          <div className="flex shrink-0 items-center gap-2">
            <Button
              variant="ghost"
              size="sm"
              onClick={toggleTheme}
              aria-label="Toggle color theme"
              title={theme === "dark" ? "Switch to light mode" : "Switch to dark mode"}
            >
              {theme === "dark" ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
            </Button>

            <button
              type="button"
              {...({ popoverTarget: "user-menu-popover" } as Record<string, string>)}
              aria-label="Account menu"
              className="inline-flex h-8 items-center gap-2 rounded-lg border border-slate-200 bg-white px-2.5 text-xs font-medium text-slate-700 shadow-xs transition-colors hover:bg-slate-50 dark:border-slate-800 dark:bg-slate-900 dark:text-slate-200 dark:hover:bg-slate-800 cursor-pointer"
            >
              <span className="flex h-5 w-5 items-center justify-center rounded-full bg-indigo-100 text-[10px] font-semibold text-indigo-700 dark:bg-indigo-950 dark:text-indigo-300">
                {initials}
              </span>
              {username && (
                <span className="hidden max-w-28 truncate sm:inline">{username}</span>
              )}
              <ChevronDown className="h-3.5 w-3.5 text-slate-400" aria-hidden="true" />
            </button>

            <div
              id="user-menu-popover"
              {...({ popover: "auto" } as Record<string, string>)}
              className="fixed inset-auto top-14 right-4 left-auto m-0 w-64 rounded-xl border border-slate-200 bg-white p-3 text-slate-900 shadow-lg sm:right-6 dark:border-slate-800 dark:bg-slate-900 dark:text-slate-100"
            >
              <div className="flex items-center justify-between gap-2 border-b border-slate-100 pb-2.5 dark:border-slate-800">
                <span className="truncate text-xs font-medium text-slate-700 dark:text-slate-300">
                  {username ?? "Signed in"}
                </span>
                <Badge tone="indigo">{PERSONA_LABELS[persona]}</Badge>
              </div>

              {showPersonaSwitcher && (
                <div className="mt-3">
                  <Select
                    aria-label="Active persona"
                    label="Persona"
                    value={persona}
                    onChange={(e) => onChangePersona(e.target.value as Persona)}
                  >
                    <option value="operator">Operator</option>
                    <option value="tenant_admin">Tenant Admin</option>
                    <option value="tenant_dev">Tenant Developer</option>
                  </Select>
                </div>
              )}

              {onSignOut && (
                <div className="mt-3 border-t border-slate-100 pt-2.5 dark:border-slate-800">
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={onSignOut}
                    className="w-full justify-start"
                  >
                    <LogOut className="h-4 w-4" />
                    Sign out
                  </Button>
                </div>
              )}
            </div>
          </div>
        </header>

        <main id="main-content" className="mx-auto w-full max-w-6xl flex-1 px-4 py-6 sm:px-6">
          {children}
        </main>
      </div>
    </div>
  );
}
