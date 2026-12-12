import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import Keycloak from "keycloak-js";
import { setApiAuthContext, type Tenant } from "../api";
import { getSavedPersona, PERSONA_STORAGE_KEY, type Persona } from "../components/registry";

export const KEYCLOAK_URL =
  import.meta.env.VITE_KEYCLOAK_URL ?? "http://localhost:8081";
const AUTH_TARGET_STORAGE_KEY = "appfabric_auth_target";
const AUTH_REALM_STORAGE_KEY = "appfabric_auth_realm";
const CLIENT_ID = "security-admin-console";
export const AUTH_BYPASS = import.meta.env.VITE_AUTH_BYPASS === "true";

export type AuthTarget = {
  serverUrl: string;
  realm: string;
};

export type AuthContextValue = {
  authenticated: boolean;
  loading: boolean;
  error: string | null;
  realm: string | null;
  username: string | null;
  email: string | null;
  persona: Persona;
  token: string | null;
  keycloak: Keycloak | null;
  tenantKeycloak: Keycloak | null;
  tenantKeycloakRealm: string | null;
  tenantAuthLoading: boolean;
  login: (realmSlug: string) => Promise<void>;
  logout: () => Promise<void>;
  ensureTenantSession: (
    tenant: Pick<Tenant, "slug" | "realm_id" | "issuer_url">
  ) => Promise<void>;
  setDevPersonaOverride?: (persona: Persona) => void;
};

const AuthContext = createContext<AuthContextValue | null>(null);

export function parseTenantIssuer(tenant?: {
  issuer_url?: string;
  realm_id?: string;
  slug?: string;
}): AuthTarget {
  const fallbackRealm = tenant?.realm_id || tenant?.slug || "master";
  if (tenant?.issuer_url) {
    try {
      const url = new URL(tenant.issuer_url);
      const match = url.pathname.match(/^(.*)\/realms\/([^/]+)\/?$/);
      if (match) {
        const basePath = match[1] === "/" ? "" : match[1];
        const browserLocal =
          typeof window !== "undefined" &&
          (window.location.hostname === "localhost" || window.location.hostname === "127.0.0.1");
        const serverUrl =
          browserLocal && url.hostname === "keycloak"
            ? KEYCLOAK_URL
            : `${url.origin}${basePath}`;
        return {
          serverUrl,
          realm: tenant.realm_id || decodeURIComponent(match[2]),
        };
      }
    } catch {
      // fall through to default KEYCLOAK_URL
    }
  }
  return {
    serverUrl: KEYCLOAK_URL,
    realm: fallbackRealm,
  };
}

export function derivePersona(_kc: Keycloak, realm: string): Persona {
  if (realm === "master") {
    return "operator";
  }
  return "tenant_admin";
}

function hasOidcCallbackParams(): boolean {
  const search = new URLSearchParams(window.location.search);
  if (search.has("code") || search.has("state") || search.has("error")) {
    return true;
  }
  const hash = window.location.hash;
  return hash.includes("state=") || hash.includes("code=") || hash.includes("error=");
}

function extractOidcError(): string | null {
  const search = new URLSearchParams(window.location.search);
  const err = search.get("error");
  if (err) {
    const desc = search.get("error_description");
    return desc ? `${err}: ${desc}` : err;
  }
  if (window.location.hash.includes("error=")) {
    const hashParams = new URLSearchParams(window.location.hash.replace(/^#/, ""));
    const hashErr = hashParams.get("error");
    if (hashErr) {
      const desc = hashParams.get("error_description");
      return desc ? `${hashErr}: ${desc}` : hashErr;
    }
  }
  return null;
}

function cleanOidcErrorFromUrl(): void {
  const url = new URL(window.location.href);
  url.searchParams.delete("error");
  url.searchParams.delete("error_description");
  url.searchParams.delete("state");
  url.searchParams.delete("session_state");
  url.searchParams.delete("code");
  url.hash = "";
  window.history.replaceState({}, document.title, url.pathname + url.search);
}

function getStoredAuthTarget(): AuthTarget | null {
  try {
    const raw = sessionStorage.getItem(AUTH_TARGET_STORAGE_KEY);
    if (raw) {
      const parsed = JSON.parse(raw) as Partial<AuthTarget>;
      if (parsed.serverUrl && parsed.realm) {
        return { serverUrl: parsed.serverUrl, realm: parsed.realm };
      }
    }
    const legacyRealm = sessionStorage.getItem(AUTH_REALM_STORAGE_KEY);
    if (legacyRealm) {
      return { serverUrl: KEYCLOAK_URL, realm: legacyRealm };
    }
    return null;
  } catch {
    return null;
  }
}

function saveStoredAuthTarget(target: AuthTarget): void {
  try {
    sessionStorage.setItem(AUTH_TARGET_STORAGE_KEY, JSON.stringify(target));
    sessionStorage.setItem(AUTH_REALM_STORAGE_KEY, target.realm);
  } catch {
    // ignore storage errors
  }
}

function clearStoredAuthTarget(): void {
  try {
    sessionStorage.removeItem(AUTH_TARGET_STORAGE_KEY);
    sessionStorage.removeItem(AUTH_REALM_STORAGE_KEY);
  } catch {
    // ignore storage errors
  }
}

export function AuthProvider({ children }: { children: ReactNode }) {
  const [authenticated, setAuthenticated] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [realm, setRealm] = useState<string | null>(
    () => getStoredAuthTarget()?.realm ?? null
  );
  const [username, setUsername] = useState<string | null>(null);
  const [email, setEmail] = useState<string | null>(null);
  const [derivedPersona, setDerivedPersona] = useState<Persona>("operator");
  const [devPersona, setDevPersona] = useState<Persona>(() => getSavedPersona());
  const [token, setToken] = useState<string | null>(null);
  const [keycloak, setKeycloak] = useState<Keycloak | null>(null);

  const [tenantKeycloak, setTenantKeycloak] = useState<Keycloak | null>(null);
  const [tenantKeycloakRealm, setTenantKeycloakRealm] = useState<string | null>(null);
  const [tenantAuthLoading, setTenantAuthLoading] = useState(false);

  const initPromiseRef = useRef<Promise<void> | null>(null);
  const tenantTargetRef = useRef<AuthTarget | null>(null);
  const tenantPromiseRef = useRef<{ key: string; promise: Promise<void> } | null>(null);

  const persona = AUTH_BYPASS && !authenticated ? devPersona : derivedPersona;

  useEffect(() => {
    setApiAuthContext({ token, persona, realm });
  }, [token, persona, realm]);

  useEffect(() => {
    const oidcErr = extractOidcError();
    if (oidcErr) {
      clearStoredAuthTarget();
      setError(oidcErr);
      setLoading(false);
      cleanOidcErrorFromUrl();
      return;
    }

    const savedTarget = getStoredAuthTarget();
    const hasCallback = hasOidcCallbackParams();

    if (!savedTarget && !hasCallback) {
      setLoading(false);
      return;
    }

    const targetServerUrl = savedTarget?.serverUrl ?? KEYCLOAK_URL;
    const targetRealm = savedTarget?.realm ?? "appfabric";

    if (!initPromiseRef.current) {
      const kc = new Keycloak({
        url: targetServerUrl,
        realm: targetRealm,
        clientId: CLIENT_ID,
      });

      kc.onTokenExpired = () => {
        void kc
          .updateToken(30)
          .then((refreshed) => {
            if (refreshed) {
              setToken(kc.token ?? null);
            }
          })
          .catch(() => {
            clearStoredAuthTarget();
            setAuthenticated(false);
            setToken(null);
            setKeycloak(null);
            setTenantKeycloak(null);
            setTenantKeycloakRealm(null);
            setError("Session expired. Please sign in again.");
          });
      };

      kc.onAuthRefreshSuccess = () => {
        setToken(kc.token ?? null);
      };

      kc.onAuthLogout = () => {
        clearStoredAuthTarget();
        setAuthenticated(false);
        setToken(null);
        setUsername(null);
        setEmail(null);
        setKeycloak(null);
        setTenantKeycloak(null);
        setTenantKeycloakRealm(null);
        tenantTargetRef.current = null;
      };

      initPromiseRef.current = kc
        .init({
          onLoad: "check-sso",
          pkceMethod: "S256",
          checkLoginIframe: false,
        })
        .then((auth) => {
          if (auth) {
            const parsed = kc.tokenParsed as
              | { preferred_username?: string; name?: string; email?: string }
              | undefined;
            setKeycloak(kc);
            setRealm(targetRealm);
            setToken(kc.token ?? null);
            setUsername(parsed?.preferred_username ?? parsed?.name ?? kc.subject ?? "user");
            setEmail(parsed?.email ?? null);
            setDerivedPersona(derivePersona(kc, targetRealm));
            setAuthenticated(true);
            setError(null);
            if (targetRealm !== "appfabric") {
              tenantTargetRef.current = { serverUrl: targetServerUrl, realm: targetRealm };
              setTenantKeycloak(kc);
              setTenantKeycloakRealm(targetRealm);
            }
          } else {
            clearStoredAuthTarget();
            setAuthenticated(false);
            setToken(null);
            setKeycloak(null);
            setTenantKeycloak(null);
            setTenantKeycloakRealm(null);
          }
        })
        .catch((err: unknown) => {
          clearStoredAuthTarget();
          setAuthenticated(false);
          setToken(null);
          setKeycloak(null);
          setTenantKeycloak(null);
          setTenantKeycloakRealm(null);
          const message =
            err instanceof Error ? err.message : "Failed to initialize SSO session";
          setError(message);
        })
        .finally(() => {
          setLoading(false);
        });
    }
  }, []);

  const login = useCallback(async (realmSlug: string) => {
    const trimmed = realmSlug.trim();
    if (!trimmed) {
      setError("Please select or enter a workspace realm.");
      return;
    }
    setError(null);
    saveStoredAuthTarget({ serverUrl: KEYCLOAK_URL, realm: trimmed });
    const kc = new Keycloak({
      url: KEYCLOAK_URL,
      realm: trimmed,
      clientId: CLIENT_ID,
    });
    await kc.init({
      pkceMethod: "S256",
      checkLoginIframe: false,
    });
    await kc.login({
      redirectUri: window.location.href,
    });
  }, []);

  const ensureTenantSession = useCallback(
    async (tenant: Pick<Tenant, "slug" | "realm_id" | "issuer_url">) => {
      if (!authenticated || !keycloak) {
        return;
      }

      const target = parseTenantIssuer(tenant);

      if (realm === "master") {
        tenantTargetRef.current = target;
        setTenantKeycloak(keycloak);
        setTenantKeycloakRealm("master");
        return;
      }

      if (realm === target.realm && keycloak.authenticated) {
        tenantTargetRef.current = target;
        setTenantKeycloak(keycloak);
        setTenantKeycloakRealm(target.realm);
        return;
      }

      const targetKey = `${target.serverUrl}::${target.realm}`;
      if (
        tenantTargetRef.current?.serverUrl === target.serverUrl &&
        tenantTargetRef.current?.realm === target.realm
      ) {
        return;
      }

      if (tenantPromiseRef.current?.key === targetKey) {
        await tenantPromiseRef.current.promise;
        return;
      }

      const run = (async () => {
        setTenantAuthLoading(true);
        try {
          const kc = new Keycloak({
            url: target.serverUrl,
            realm: target.realm,
            clientId: CLIENT_ID,
          });
          kc.onTokenExpired = () => {
            void kc.updateToken(30).catch(() => {
              setTenantKeycloak(null);
              setTenantKeycloakRealm(null);
              tenantTargetRef.current = null;
            });
          };

          const auth = await kc.init({
            pkceMethod: "S256",
            checkLoginIframe: false,
          });

          if (auth && kc.authenticated) {
            tenantTargetRef.current = target;
            setTenantKeycloak(kc);
            setTenantKeycloakRealm(target.realm);
          } else {
            saveStoredAuthTarget(target);
            await kc.login({
              idpHint: "appfabric",
              redirectUri: window.location.href,
            });
          }
        } catch (err: unknown) {
          const message =
            err instanceof Error
              ? err.message
              : `Failed to broker session for realm ${target.realm}`;
          setError(message);
        } finally {
          setTenantAuthLoading(false);
          if (tenantPromiseRef.current?.key === targetKey) {
            tenantPromiseRef.current = null;
          }
        }
      })();

      tenantPromiseRef.current = { key: targetKey, promise: run };
      await run;
    },
    [authenticated, keycloak, realm]
  );

  const logout = useCallback(async () => {
    clearStoredAuthTarget();
    const activeKc = keycloak;
    setAuthenticated(false);
    setToken(null);
    setUsername(null);
    setEmail(null);
    setRealm(null);
    setKeycloak(null);
    setTenantKeycloak(null);
    setTenantKeycloakRealm(null);
    tenantTargetRef.current = null;
    if (activeKc) {
      await activeKc.logout({
        redirectUri: window.location.origin + "/",
      });
    }
  }, [keycloak]);

  const setDevPersonaOverride = useCallback((next: Persona) => {
    if (!AUTH_BYPASS) return;
    setDevPersona(next);
    try {
      localStorage.setItem(PERSONA_STORAGE_KEY, next);
    } catch {
      // ignore storage errors
    }
  }, []);

  const value = useMemo<AuthContextValue>(
    () => ({
      authenticated,
      loading,
      error,
      realm,
      username,
      email,
      persona,
      token,
      keycloak,
      tenantKeycloak,
      tenantKeycloakRealm,
      tenantAuthLoading,
      login,
      logout,
      ensureTenantSession,
      ...(AUTH_BYPASS ? { setDevPersonaOverride } : {}),
    }),
    [
      authenticated,
      loading,
      error,
      realm,
      username,
      email,
      persona,
      token,
      keycloak,
      tenantKeycloak,
      tenantKeycloakRealm,
      tenantAuthLoading,
      login,
      logout,
      ensureTenantSession,
      setDevPersonaOverride,
    ]
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) {
    throw new Error("useAuth must be used inside AuthProvider");
  }
  return ctx;
}
