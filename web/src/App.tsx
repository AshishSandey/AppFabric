import { useEffect, useState, type FormEvent } from "react";
import { SubscriptionsPanel } from "./components/SubscriptionsPanel";

type Status = {
  service: string;
  version: string;
  status: string;
  started_at: string;
};

type Tenant = {
  id: string;
  slug: string;
  name: string;
  plan: string;
  status: string;
  created_at: string;
};

export default function App() {
  const [status, setStatus] = useState<Status | null>(null);
  const [tenants, setTenants] = useState<Tenant[]>([]);
  const [error, setError] = useState("");
  const [name, setName] = useState("");
  const [slug, setSlug] = useState("");

  async function load() {
    try {
      const [statusRes, tenantsRes] = await Promise.all([
        fetch("/api/v1/status"),
        fetch("/api/v1/tenants"),
      ]);
      if (!statusRes.ok || !tenantsRes.ok) {
        throw new Error("api error");
      }
      setStatus(await statusRes.json());
      const body = await tenantsRes.json();
      setTenants(body.tenants ?? []);
      setError("");
    } catch {
      setError("API unreachable — start the Go server on :8080");
    }
  }

  useEffect(() => {
    void load();
  }, []);

  async function createTenant(event: FormEvent) {
    event.preventDefault();
    const res = await fetch("/api/v1/tenants", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ name, slug }),
    });
    if (!res.ok) {
      const body = await res.json().catch(() => ({}));
      setError(body.error ?? "create failed");
      return;
    }
    setName("");
    setSlug("");
    setError("");
    await load();
  }

  return (
    <main>
      <header>
        <h1>Control Plane</h1>
        <p className={error ? "error" : "ok"}>
          {error || (status ? `${status.service} · ${status.status}` : "checking…")}
        </p>
      </header>

      <section>
        <h2>Create tenant</h2>
        <form onSubmit={createTenant}>
          <input
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="Name"
            required
          />
          <input
            value={slug}
            onChange={(e) => setSlug(e.target.value)}
            placeholder="slug"
            required
          />
          <button type="submit">Create</button>
        </form>
      </section>

      <section>
        <h2>Tenants ({tenants.length})</h2>
        {tenants.length === 0 ? (
          <p className="muted">No tenants yet.</p>
        ) : (
          <table>
            <thead>
              <tr>
                <th>Name</th>
                <th>Slug</th>
                <th>Plan</th>
                <th>Status</th>
              </tr>
            </thead>
            <tbody>
              {tenants.map((t) => (
                <tr key={t.id}>
                  <td>{t.name}</td>
                  <td>{t.slug}</td>
                  <td>{t.plan}</td>
                  <td>{t.status}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </section>

      <SubscriptionsPanel tenants={tenants} />
    </main>
  );
}