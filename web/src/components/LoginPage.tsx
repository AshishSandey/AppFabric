import { useState } from "react";
import { KeyRound, Moon, ShieldCheck, Sun } from "lucide-react";
import { useAuth } from "../auth/AuthContext";
import {
  Alert,
  Button,
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
  useTheme,
} from "../ui";

export function LoginPage() {
  const { login, error: authError } = useAuth();
  const { theme, toggleTheme } = useTheme();

  const [submittingRealm, setSubmittingRealm] = useState<string | null>(null);
  const [submitError, setSubmitError] = useState<string | null>(null);

  async function handleLogin(realmSlug: string) {
    setSubmitError(null);
    setSubmittingRealm(realmSlug);
    try {
      await login(realmSlug);
    } catch (err: unknown) {
      const msg =
        err instanceof Error ? err.message : "Failed to start SSO sign-in";
      setSubmitError(msg);
      setSubmittingRealm(null);
    }
  }

  const displayError = submitError ?? authError;
  const isSubmitting = submittingRealm !== null;

  return (
    <div className="relative flex min-h-screen flex-col items-center justify-center bg-slate-50 px-4 py-12 text-slate-900 dark:bg-slate-950 dark:text-slate-100">
      <div className="absolute right-4 top-4 sm:right-6 sm:top-6">
        <Button
          variant="ghost"
          size="sm"
          onClick={toggleTheme}
          aria-label="Toggle color theme"
          title={theme === "dark" ? "Switch to light mode" : "Switch to dark mode"}
        >
          {theme === "dark" ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
        </Button>
      </div>

      <div className="w-full max-w-md space-y-6">
        <div className="flex flex-col items-center text-center">
          <div className="flex h-11 w-11 items-center justify-center rounded-xl bg-indigo-600 text-sm font-bold text-white shadow-sm dark:bg-indigo-500">
            AF
          </div>
          <h1 className="mt-4 text-2xl font-semibold tracking-tight text-slate-900 dark:text-slate-50">
            AppFabric Control Plane
          </h1>
          <p className="mt-1 text-sm text-slate-500 dark:text-slate-400">
            Multi-tenant OAuth 2.0 PKCE authentication
          </p>
        </div>

        <Card>
          <CardHeader>
            <div>
              <CardTitle>Sign in to Workspace</CardTitle>
              <CardDescription>
                Continue with your AppFabric SSO account to access your tenants.
              </CardDescription>
            </div>
            <ShieldCheck className="h-5 w-5 text-indigo-600 dark:text-indigo-400" />
          </CardHeader>
          <CardContent className="space-y-4">
            {displayError && (
              <Alert tone="danger" title="Authentication error">
                {displayError}
              </Alert>
            )}

            <Button
              type="button"
              className="w-full"
              loading={submittingRealm === "appfabric"}
              disabled={isSubmitting}
              onClick={() => void handleLogin("appfabric")}
            >
              <KeyRound className="h-4 w-4" />
              Sign in with SSO
            </Button>

            <div className="flex items-center justify-center border-t border-slate-200 pt-3 dark:border-slate-800">
              <button
                type="button"
                disabled={isSubmitting}
                onClick={() => void handleLogin("master")}
                className="text-xs font-medium text-slate-500 hover:text-indigo-600 hover:underline disabled:opacity-50 dark:text-slate-400 dark:hover:text-indigo-400 cursor-pointer"
              >
                {submittingRealm === "master"
                  ? "Redirecting to Operator sign in…"
                  : "Operator sign in (master)"}
              </button>
            </div>
          </CardContent>
        </Card>
      </div>
    </div>
  );
}
