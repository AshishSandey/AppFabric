import { useEffect, useState } from "react";
import { Receipt, RefreshCw, ShieldAlert } from "lucide-react";
import {
  fetchTenantInvoices,
  fetchTenantUsage,
  triggerBillingRollup,
  type KillBillInvoice,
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
  ProgressBar,
  Table,
  Tbody,
  Td,
  Th,
  Thead,
  Tr,
} from "../ui";
import type { Persona } from "./registry";

type Props = {
  selectedTenantId: string;
  persona: Persona;
};

export function BillingPanel({ selectedTenantId, persona }: Props) {
  const [invoices, setInvoices] = useState<KillBillInvoice[]>([]);
  const [usage, setUsage] = useState<TenantUsageSummary | null>(null);
  const [loading, setLoading] = useState(false);
  const [rollingUp, setRollingUp] = useState(false);
  const [error, setError] = useState("");
  const [rollupMessage, setRollupMessage] = useState("");

  async function refreshBilling() {
    if (!selectedTenantId) {
      setInvoices([]);
      setUsage(null);
      return;
    }
    setLoading(true);
    try {
      const [inv, u] = await Promise.all([
        fetchTenantInvoices(selectedTenantId),
        persona === "tenant_admin"
          ? fetchTenantUsage(selectedTenantId)
          : Promise.resolve(null),
      ]);
      setInvoices(inv);
      setUsage(u);
      setError("");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to load billing data");
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    setRollupMessage("");
    void refreshBilling();
  }, [selectedTenantId, persona]);

  async function handleRollup() {
    setRollingUp(true);
    setError("");
    setRollupMessage("");
    try {
      const res = await triggerBillingRollup();
      setRollupMessage(
        `Billing rollup completed: ${res.synced_tenants} tenant(s) synced, ${res.records_pushed} usage record(s) pushed.`
      );
      await refreshBilling();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to trigger billing rollup");
    } finally {
      setRollingUp(false);
    }
  }

  return (
    <div className="space-y-6">
      <Alert tone="info" title="Phase 0 Sandbox Mode">
        Kill Bill is configured for sandbox/test PSP mode until entity formation (Legal-green).
      </Alert>

      {error && (
        <Alert
          tone="danger"
          title="Billing error"
          action={
            <Button
              variant="secondary"
              size="sm"
              loading={loading}
              onClick={() => void refreshBilling()}
            >
              Retry
            </Button>
          }
        >
          {error}
        </Alert>
      )}

      {rollupMessage && (
        <Alert tone="success" title="Rollup Complete">
          {rollupMessage}
        </Alert>
      )}

      {persona === "operator" && (
        <Card>
          <CardHeader>
            <div>
              <CardTitle>Billing Rollup Operations</CardTitle>
              <CardDescription>
                Sync metered OpenMeter usage across all active tenants into Kill Bill.
              </CardDescription>
            </div>
            <Button size="sm" loading={rollingUp} onClick={() => void handleRollup()}>
              <RefreshCw className="h-4 w-4" />
              Trigger Billing Rollup
            </Button>
          </CardHeader>
        </Card>
      )}

      {persona === "tenant_admin" && selectedTenantId && (
        <Card>
          <CardHeader>
            <div>
              <CardTitle>Cross-Component Quota & Usage</CardTitle>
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
                    <Td className="text-xs text-slate-500 dark:text-slate-400">
                      {inv.invoiceDate}
                    </Td>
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
