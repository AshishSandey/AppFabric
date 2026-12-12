import {
  Component,
  useEffect,
  useMemo,
  useState,
  type ErrorInfo,
  type MouseEvent,
  type ReactNode,
} from "react";
import {
  AdminClientProvider,
  AdminUi,
  KeycloakProvider,
  routes,
  type AdminEnvironment,
} from "@keycloak/keycloak-admin-ui";
import {
  createMemoryRouter,
  RouterProvider,
  type RouteObject,
} from "react-router-dom";
import i18next, { type i18n as I18nInstance } from "i18next";
import FetchBackend from "i18next-fetch-backend";
import { I18nextProvider, initReactI18next } from "react-i18next";
import { ExternalLink, RefreshCw, ShieldAlert } from "lucide-react";
import { parseTenantIssuer, useAuth } from "../auth/AuthContext";
import { Alert, Button, Card, CardContent, EmptyState, useTheme } from "../ui";
import type { Persona } from "./registry";
import "../styles/keycloak-overrides.css";

export type IamUsersQuota = {
  current: number;
  limit: number;
  enforcement: string;
};

type Props = {
  tenantSlug?: string;
  tenantName?: string;
  tenantRealmId?: string;
  tenantIssuerUrl?: string;
  persona: Persona;
  iamSection?: string;
  iamUsersQuota?: IamUsersQuota;
};

type ErrorBoundaryProps = {
  fallbackUrl: string;
  onReset: () => void;
  children: ReactNode;
};

type ErrorBoundaryState = {
  error: Error | null;
};

class KeycloakErrorBoundary extends Component<
  ErrorBoundaryProps,
  ErrorBoundaryState
> {
  state: ErrorBoundaryState = { error: null };

  static getDerivedStateFromError(error: Error): ErrorBoundaryState {
    return { error };
  }

  componentDidCatch(_error: Error, _info: ErrorInfo) {
    // Error is surfaced in the fallback Alert UI
  }

  render() {
    if (this.state.error) {
      return (
        <Alert
          tone="danger"
          title="IAM Admin UI could not be loaded"
          action={
            <div className="flex items-center gap-2">
              <Button
                variant="secondary"
                size="sm"
                onClick={() => {
                  this.setState({ error: null });
                  this.props.onReset();
                }}
              >
                <RefreshCw className="h-3.5 w-3.5" />
                Retry
              </Button>
              <a
                href={this.props.fallbackUrl}
                target="_blank"
                rel="noreferrer"
                className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 text-xs font-medium text-slate-700 shadow-xs hover:bg-slate-50 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-200 dark:hover:bg-slate-800"
              >
                <span>Open Standalone</span>
                <ExternalLink className="h-3.5 w-3.5" />
              </a>
            </div>
          }
        >
          {this.state.error.message ||
            "Check that the IAM service is running and Web Origins allow this console."}
        </Alert>
      );
    }

    return this.props.children;
  }
}

type KeycloakMessageEntry = {
  key: string;
  value: string;
};

function createKeycloakI18n(serverBaseUrl: string): I18nInstance {
  if (!i18next.isInitialized) {
    void i18next
      .use(FetchBackend)
      .use(initReactI18next)
      .init({
        lng: "en",
        fallbackLng: "en",
        ns: ["common"],
        defaultNS: "common",
        interpolation: {
          escapeValue: false,
        },
        backend: {
          loadPath: `${serverBaseUrl}/resources/master/admin/{{lng}}`,
          parse: (data: string) => {
            const parsed: unknown = JSON.parse(data);
            if (Array.isArray(parsed)) {
              const dict: Record<string, string> = {};
              for (const item of parsed as KeycloakMessageEntry[]) {
                if (item && typeof item.key === "string") {
                  dict[item.key] = item.value;
                }
              }
              return dict;
            }
            return parsed as Record<string, string>;
          },
        },
      });
  }
  return i18next;
}

export function KeycloakAdminEmbed({
  tenantSlug,
  tenantRealmId,
  tenantIssuerUrl,
  persona,
  iamSection = "users",
  iamUsersQuota,
}: Props) {
  const { theme } = useTheme();
  const {
    keycloak,
    realm: authSessionRealm,
    tenantKeycloak,
    tenantKeycloakRealm,
    tenantAuthLoading,
  } = useAuth();
  const [i18nReady, setI18nReady] = useState(false);
  const [i18nError, setI18nError] = useState("");
  const [retryKey, setRetryKey] = useState(0);

  const { serverUrl: serverBaseUrl, realm: targetRealm } = useMemo(
    () =>
      parseTenantIssuer({
        issuer_url: tenantIssuerUrl,
        realm_id: tenantRealmId,
        slug: tenantSlug,
      }),
    [tenantIssuerUrl, tenantRealmId, tenantSlug]
  );

  const i18nInstance = useMemo(
    () => createKeycloakI18n(serverBaseUrl),
    [serverBaseUrl, retryKey]
  );

  useEffect(() => {
    let active = true;
    setI18nReady(false);
    setI18nError("");

    const handleInitialized = () => {
      if (active) setI18nReady(true);
    };
    const handleFailed = (_lng: string, _ns: string, msg: string) => {
      if (active) {
        setI18nError(msg || "Failed to load IAM localization bundle");
        setI18nReady(true);
      }
    };

    if (i18nInstance.isInitialized) {
      setI18nReady(true);
    } else {
      i18nInstance.on("initialized", handleInitialized);
      i18nInstance.on("failedLoading", handleFailed);
    }

    return () => {
      active = false;
      i18nInstance.off("initialized", handleInitialized);
      i18nInstance.off("failedLoading", handleFailed);
    };
  }, [i18nInstance]);

  const activeTenantKc =
    tenantKeycloak && tenantKeycloakRealm === targetRealm
      ? tenantKeycloak
      : keycloak && authSessionRealm === targetRealm
        ? keycloak
        : undefined;

  const isMasterOperator =
    persona === "operator" && keycloak && authSessionRealm === "master";
  const authRealm = activeTenantKc
    ? targetRealm
    : isMasterOperator
      ? "master"
      : targetRealm;
  const sharedKeycloak = activeTenantKc ?? (isMasterOperator ? keycloak : undefined);

  const environment: AdminEnvironment = useMemo(
    () => ({
      serverBaseUrl,
      realm: authRealm,
      clientId: "security-admin-console",
      resourceUrl: `${serverBaseUrl}/resources/master/admin`,
      logo: "",
      logoUrl: "",
      darkMode: theme === "dark",
      adminBaseUrl:
        import.meta.env.VITE_KEYCLOAK_ADMIN_BASE ??
        `${window.location.origin}/kc`,
      consoleBaseUrl: `${serverBaseUrl}/admin/${targetRealm}/console`,
      masterRealm: "master",
      resourceVersion: "26.8.2",
    }),
    [serverBaseUrl, authRealm, targetRealm, theme]
  );

  const router = useMemo(
    () =>
      createMemoryRouter(
        [
          {
            path: "/",
            element: <AdminUi />,
            children: routes as RouteObject[],
          },
        ],
        {
          initialEntries: [`/${targetRealm}/${iamSection}`],
        }
      ),
    [targetRealm, retryKey]
  );

  useEffect(() => {
    if (!tenantSlug) return;
    void router.navigate(`/${targetRealm}/${iamSection}`);
  }, [router, tenantSlug, targetRealm, iamSection]);

  if (!tenantSlug) {
    return (
      <Card>
        <CardContent className="py-10">
          <EmptyState
            icon={<ShieldAlert className="h-5 w-5" />}
            title="No tenant selected"
            description="Select a tenant in the top bar to open its IAM Admin Console."
          />
        </CardContent>
      </Card>
    );
  }

  const fallbackConsoleUrl = `${serverBaseUrl}/admin/${targetRealm}/console/`;
  const isReadOnly = persona === "tenant_dev";
  const isQuotaBlocked =
    Boolean(iamUsersQuota) &&
    iamUsersQuota!.limit >= 0 &&
    iamUsersQuota!.current >= iamUsersQuota!.limit &&
    iamUsersQuota!.enforcement === "hard_block";

  const embedClassNames = [
    "af-kc-embed",
    theme === "dark" ? "pf-v5-theme-dark" : "",
    persona === "tenant_admin" || persona === "tenant_dev"
      ? "af-kc-hide-realm-switcher"
      : "",
    isReadOnly ? "af-kc-readonly" : "",
    isQuotaBlocked ? "af-kc-quota-blocked" : "",
  ]
    .filter(Boolean)
    .join(" ");

  const handleEmbedClick = (e: MouseEvent<HTMLDivElement>) => {
    if (
      e.defaultPrevented ||
      e.metaKey ||
      e.ctrlKey ||
      e.shiftKey ||
      e.altKey ||
      e.button !== 0
    ) {
      return;
    }
    const anchor = (e.target as HTMLElement | null)?.closest(
      "a[href]"
    ) as HTMLAnchorElement | null;
    if (!anchor) return;
    const href = anchor.getAttribute("href");
    if (
      !href ||
      href.startsWith("http://") ||
      href.startsWith("https://") ||
      href.startsWith("mailto:")
    ) {
      return;
    }
    if (href.startsWith("/")) {
      e.preventDefault();
      void router.navigate(href);
    } else if (href.startsWith("#/")) {
      e.preventDefault();
      void router.navigate(href.slice(1));
    }
  };

  return (
    <div className="space-y-4">
      {isQuotaBlocked && iamUsersQuota && (
        <Alert tone="warning" title="IAM users quota exhausted">
          <span className="tabular-nums">
            {iamUsersQuota.current}/{iamUsersQuota.limit}
          </span>{" "}
          users reached (<span className="font-mono">hard_block</span>). User creation is
          disabled — upgrade your plan in the Settings tab to add more users.
        </Alert>
      )}

      {i18nError && (
        <Alert
          tone="danger"
          title="IAM localization unreachable"
          action={
            <div className="flex items-center gap-2">
              <Button
                variant="secondary"
                size="sm"
                onClick={() => setRetryKey((k) => k + 1)}
              >
                <RefreshCw className="h-3.5 w-3.5" />
                Retry
              </Button>
              <a
                href={fallbackConsoleUrl}
                target="_blank"
                rel="noreferrer"
                className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 text-xs font-medium text-slate-700 shadow-xs hover:bg-slate-50 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-200 dark:hover:bg-slate-800"
              >
                <span>Open Standalone</span>
                <ExternalLink className="h-3.5 w-3.5" />
              </a>
            </div>
          }
        >
          {i18nError}
        </Alert>
      )}

      <div>
        {!i18nReady || tenantAuthLoading || !sharedKeycloak ? (
          <div
            className="flex flex-col items-center justify-center gap-3 rounded-xl border border-slate-200 bg-white py-16 text-center dark:border-slate-800 dark:bg-slate-900/60"
            aria-label="Connecting to tenant IAM"
          >
            <div className="h-7 w-7 animate-spin rounded-full border-2 border-indigo-600 border-t-transparent dark:border-indigo-400" />
            <p className="text-sm text-slate-500 dark:text-slate-400">
              Connecting to tenant IAM…
            </p>
          </div>
        ) : (
          <div
            key={`${targetRealm}-${retryKey}`}
            className={embedClassNames}
            onClick={handleEmbedClick}
          >
            <KeycloakErrorBoundary
              fallbackUrl={fallbackConsoleUrl}
              onReset={() => setRetryKey((k) => k + 1)}
            >
              <I18nextProvider i18n={i18nInstance}>
                <KeycloakProvider environment={environment} keycloak={sharedKeycloak}>
                  <AdminClientProvider>
                    <RouterProvider router={router} />
                  </AdminClientProvider>
                </KeycloakProvider>
              </I18nextProvider>
            </KeycloakErrorBoundary>
          </div>
        )}
      </div>
    </div>
  );
}
