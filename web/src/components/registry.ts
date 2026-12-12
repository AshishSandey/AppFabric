import {
  Bell,
  Database,
  Flag,
  GitBranch,
  HardDrive,
  Radio,
  Scale,
  ShieldCheck,
  type LucideIcon,
} from "lucide-react";
import type { ComponentCatalogItem, Subscription } from "../api";

export type Persona = "operator" | "tenant_admin" | "tenant_dev";

export const PERSONA_STORAGE_KEY = "appfabric_persona";

export const PERSONA_LABELS: Record<Persona, string> = {
  operator: "Operator",
  tenant_admin: "Tenant Admin",
  tenant_dev: "Tenant Developer",
};

export type RegistryGroup = "components" | "suite";

export type RegistryEntry = {
  id: string;
  name: string;
  group: RegistryGroup;
  description: string;
  icon: LucideIcon;
  comingSoon?: boolean;
  apiBasePath: string;
  cloudEventType: string;
};

export const COMPONENTS: RegistryEntry[] = [
  {
    id: "iam",
    name: "IAM",
    group: "components",
    description: "Tenant realm isolation, OIDC identity federation, and RBAC.",
    icon: ShieldCheck,
    apiBasePath: "/api/v1/tenants/{tenantId}/subscriptions/iam",
    cloudEventType: "appfabric.iam.auth.event",
  },
  {
    id: "database",
    name: "Database",
    group: "components",
    description: "Managed PostgreSQL instances, schemas, and connection pooling.",
    icon: Database,
    apiBasePath: "/api/v1/tenants/{tenantId}/subscriptions/database",
    cloudEventType: "appfabric.database.query.executed",
  },
  {
    id: "storage",
    name: "Storage",
    group: "components",
    description: "S3-compatible object storage buckets and lifecycle policies.",
    icon: HardDrive,
    apiBasePath: "/api/v1/tenants/{tenantId}/subscriptions/storage",
    cloudEventType: "appfabric.storage.object.written",
  },
  {
    id: "events",
    name: "Events",
    group: "components",
    description: "CloudEvents ingestion, OpenMeter metering, and event routing.",
    icon: Radio,
    apiBasePath: "/api/v1/tenants/{tenantId}/subscriptions/events",
    cloudEventType: "appfabric.events.message.published",
  },
];

export const SUITE: RegistryEntry[] = [
  {
    id: "rules",
    name: "Rules",
    group: "suite",
    description: "Declarative policy and business rule evaluation engine.",
    icon: Scale,
    comingSoon: true,
    apiBasePath: "/api/v1/tenants/{tenantId}/subscriptions/rules",
    cloudEventType: "appfabric.rules.evaluated",
  },
  {
    id: "flags",
    name: "Flags",
    group: "suite",
    description: "Progressive feature flags and per-tenant rollout targeting.",
    icon: Flag,
    comingSoon: true,
    apiBasePath: "/api/v1/tenants/{tenantId}/subscriptions/flags",
    cloudEventType: "appfabric.flags.evaluated",
  },
  {
    id: "workflows",
    name: "Workflows",
    group: "suite",
    description: "Durable background orchestration and scheduled automations.",
    icon: GitBranch,
    comingSoon: true,
    apiBasePath: "/api/v1/tenants/{tenantId}/subscriptions/workflows",
    cloudEventType: "appfabric.workflows.completed",
  },
  {
    id: "notifications",
    name: "Notifications",
    group: "suite",
    description: "Multi-channel email, webhook, and in-app notification delivery.",
    icon: Bell,
    comingSoon: true,
    apiBasePath: "/api/v1/tenants/{tenantId}/subscriptions/notifications",
    cloudEventType: "appfabric.notifications.dispatched",
  },
];

export const ALL_REGISTRY_ENTRIES: RegistryEntry[] = [...COMPONENTS, ...SUITE];

export type ResolvedRegistryEntry = RegistryEntry & {
  catalogItem?: ComponentCatalogItem;
  subscription?: Subscription;
  inCatalog: boolean;
  isEnrolled: boolean;
  badgeType: "soon" | "enroll" | null;
};

export function resolveRegistry(
  catalog: ComponentCatalogItem[],
  subscriptions: Subscription[],
  catalogLoaded: boolean
): ResolvedRegistryEntry[] {
  return ALL_REGISTRY_ENTRIES.map((entry) => {
    const catalogItem = catalog.find((c) => c.id === entry.id);
    const inCatalog = Boolean(catalogItem) && !entry.comingSoon;
    const subscription = subscriptions.find((s) => s.component === entry.id);
    const isEnrolled = Boolean(subscription && subscription.status !== "cancelled");

    let badgeType: "soon" | "enroll" | null = null;
    if (entry.comingSoon || (catalogLoaded && !catalogItem)) {
      badgeType = "soon";
    } else if (catalogLoaded && catalogItem && !isEnrolled) {
      badgeType = "enroll";
    }

    return {
      ...entry,
      catalogItem,
      subscription,
      inCatalog,
      isEnrolled,
      badgeType,
    };
  });
}

export function getSavedPersona(): Persona {
  try {
    const saved = localStorage.getItem(PERSONA_STORAGE_KEY);
    if (saved === "operator" || saved === "tenant_admin" || saved === "tenant_dev") {
      return saved;
    }
  } catch {
    // ignore storage errors
  }
  return "operator";
}
