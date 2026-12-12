package metering

import "time"

const (
	EnforcementHardBlock = "hard_block"
	EnforcementSoftWarn  = "soft_warn"
)

// Config configures the OpenMeter client (Kong Konnect Cloud Free Tier or self-hosted).
type Config struct {
	BaseURL    string
	APIKey     string
	APIVersion string // "v3" for Kong Konnect (/v3/openmeter/*); auto-detected if BaseURL contains konghq.com
	Timeout    time.Duration
}

// CloudEvent represents a CloudEvents v1.0 usage event emitted to OpenMeter.
type CloudEvent struct {
	ID      string         `json:"id"`
	Source  string         `json:"source"`
	Type    string         `json:"type"`
	Subject string         `json:"subject"`
	Time    time.Time      `json:"time"`
	Data    map[string]any `json:"data,omitempty"`
}

// EntitlementCheckResult represents the evaluated quota state for a tenant feature.
type EntitlementCheckResult struct {
	FeatureKey  string     `json:"feature_key"`
	Allowed     bool       `json:"allowed"`
	Enforcement string     `json:"enforcement"`
	Current     float64    `json:"current"`
	Limit       float64    `json:"limit"`
	Remaining   float64    `json:"remaining"`
	Overage     float64    `json:"overage"`
	ResetAt     *time.Time `json:"reset_at,omitempty"`
}

// MeterSpec defines a declarative OpenMeter meter and its free-tier policy.
type MeterSpec struct {
	Component   string
	MeterSlug   string
	EventType   string
	Aggregation string
	FreeLimit   float64
	Unit        string
	Enforcement string
}

// DefaultMeters returns the locked AppFabric component meters and freemium caps.
func DefaultMeters() []MeterSpec {
	return []MeterSpec{
		{
			Component:   "iam",
			MeterSlug:   "iam_users",
			EventType:   "iam.user.active",
			Aggregation: "MAX",
			FreeLimit:   30,
			Unit:        "users",
			Enforcement: EnforcementHardBlock,
		},
		{
			Component:   "database",
			MeterSlug:   "db_storage_bytes",
			EventType:   "database.storage.snapshot",
			Aggregation: "MAX",
			FreeLimit:   524288000,
			Unit:        "bytes",
			Enforcement: EnforcementHardBlock,
		},
		{
			Component:   "storage",
			MeterSlug:   "blob_storage_bytes",
			EventType:   "storage.blob.snapshot",
			Aggregation: "MAX",
			FreeLimit:   1073741824,
			Unit:        "bytes",
			Enforcement: EnforcementHardBlock,
		},
		{
			Component:   "events",
			MeterSlug:   "events_monthly",
			EventType:   "events.published",
			Aggregation: "COUNT",
			FreeLimit:   -1,
			Unit:        "events",
			Enforcement: EnforcementSoftWarn,
		},
	}
}

// MeterUsageValue holds an aggregated meter value for a tenant window.
type MeterUsageValue struct {
	MeterSlug   string    `json:"meter_slug"`
	Subject     string    `json:"subject"`
	Value       float64   `json:"value"`
	WindowStart time.Time `json:"window_start"`
	WindowEnd   time.Time `json:"window_end"`
}
