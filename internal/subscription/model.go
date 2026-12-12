package subscription

import (
	"context"
	"errors"
	"time"
)

var (
	ErrUnauthorized = errors.New("unauthorized")
	ErrForbidden    = errors.New("forbidden")
	ErrNotFound     = errors.New("not found")
	ErrInvalidInput = errors.New("invalid input")
	ErrConflict     = errors.New("conflict")
)

type ActorRole string

const (
	RoleOperator  ActorRole = "operator"
	RoleTenant    ActorRole = "tenant"
	RoleComponent ActorRole = "component"
)

type Scope struct {
	Role     ActorRole
	TenantID string
}

type scopeContextKey struct{}

// WithScope attaches caller role and tenant scope to ctx.
func WithScope(ctx context.Context, s Scope) context.Context {
	return context.WithValue(ctx, scopeContextKey{}, s)
}

// ScopeFromContext extracts caller role and tenant scope from ctx.
func ScopeFromContext(ctx context.Context) (Scope, bool) {
	s, ok := ctx.Value(scopeContextKey{}).(Scope)
	if !ok || !IsValidRole(s.Role) {
		return Scope{}, false
	}
	return s, true
}

func IsValidRole(r ActorRole) bool {
	return r == RoleOperator || r == RoleTenant || r == RoleComponent
}

const (
	PlanFree      = "free"
	PlanPro       = "pro"
	PlanDedicated = "dedicated"

	StatusActive    = "active"
	StatusSuspended = "suspended"
	StatusCancelled = "cancelled"

	IsolationSharedPool = "shared_pool"
	IsolationDedicated  = "dedicated"

	PeriodNone    = "none"
	PeriodMonthly = "monthly"

	EnforcementHardBlock = "hard_block"
	EnforcementSoftWarn  = "soft_warn"

	ModeDelta = "delta"
	ModeGauge = "gauge"
)

type MetricSpec struct {
	Limit       int64  `json:"limit"`
	Unit        string `json:"unit"`
	Period      string `json:"period"`
	Enforcement string `json:"enforcement"`
}

type Component struct {
	ID             string                           `json:"id"`
	Name           string                           `json:"name"`
	IsolationModes []string                         `json:"isolation_modes"`
	Plans          map[string]map[string]MetricSpec `json:"plans"`
}

type UpdatePlanLimitsInput struct {
	Metrics map[string]MetricSpec `json:"metrics"`
}

type LimitOverride struct {
	Limit       int64  `json:"limit"`
	Enforcement string `json:"enforcement,omitempty"`
}

type EffectiveLimit struct {
	Limit       int64  `json:"limit"`
	Unit        string `json:"unit"`
	Period      string `json:"period"`
	Enforcement string `json:"enforcement"`
	Source      string `json:"source"`
}

type Subscription struct {
	TenantID        string                    `json:"tenant_id"`
	Component       string                    `json:"component"`
	Plan            string                    `json:"plan"`
	Status          string                    `json:"status"`
	IsolationMode   string                    `json:"isolation_mode"`
	LimitOverrides  map[string]LimitOverride  `json:"limit_overrides"`
	EffectiveLimits map[string]EffectiveLimit `json:"effective_limits"`
	CreatedAt       time.Time                 `json:"created_at"`
	UpdatedAt       time.Time                 `json:"updated_at"`
}

type UpsertSubscriptionInput struct {
	Plan           string                   `json:"plan"`
	Status         string                   `json:"status"`
	IsolationMode  string                   `json:"isolation_mode"`
	LimitOverrides map[string]LimitOverride `json:"limit_overrides,omitempty"`
}

type RecordUsageInput struct {
	Component      string     `json:"component"`
	Metric         string     `json:"metric"`
	Mode           string     `json:"mode"`
	Value          int64      `json:"value"`
	IdempotencyKey string     `json:"idempotency_key"`
	OccurredAt     *time.Time `json:"occurred_at,omitempty"`
}

type RecordUsageResult struct {
	TenantID     string `json:"tenant_id"`
	Component    string `json:"component"`
	Metric       string `json:"metric"`
	PeriodKey    string `json:"period_key"`
	Current      int64  `json:"current"`
	Limit        int64  `json:"limit"`
	Remaining    int64  `json:"remaining"`
	Deduplicated bool   `json:"deduplicated"`
}

type MetricUsage struct {
	Metric      string  `json:"metric"`
	Unit        string  `json:"unit"`
	Period      string  `json:"period"`
	Current     int64   `json:"current"`
	Limit       int64   `json:"limit"`
	Remaining   int64   `json:"remaining"`
	PercentUsed float64 `json:"percent_used"`
	Enforcement string  `json:"enforcement"`
	Source      string  `json:"source"`
}

type ComponentUsageSummary struct {
	Component     string        `json:"component"`
	Plan          string        `json:"plan"`
	Status        string        `json:"status"`
	IsolationMode string        `json:"isolation_mode"`
	Metrics       []MetricUsage `json:"metrics"`
}

type TenantUsageSummary struct {
	TenantID   string                  `json:"tenant_id"`
	Period     string                  `json:"period"`
	Components []ComponentUsageSummary `json:"components"`
}

type UsageCheckInput struct {
	Component      string `json:"component"`
	Metric         string `json:"metric"`
	RequestedDelta int64  `json:"requested_delta"`
}

type UsageCheckResult struct {
	Allowed     bool   `json:"allowed"`
	Enforcement string `json:"enforcement"`
	Status      string `json:"status"`
	Current     int64  `json:"current"`
	Projected   int64  `json:"projected"`
	Limit       int64  `json:"limit"`
	Remaining   int64  `json:"remaining"`
	Warning     bool   `json:"warning"`
	Reason      string `json:"reason"`
}

type AggregateMetricUsage struct {
	Metric       string `json:"metric"`
	Unit         string `json:"unit"`
	Period       string `json:"period"`
	TotalCurrent int64  `json:"total_current"`
}

type ComponentAggregateSummary struct {
	TotalSubscriptions  int                    `json:"total_subscriptions"`
	ActiveSubscriptions int                    `json:"active_subscriptions"`
	ByPlan              map[string]int         `json:"by_plan"`
	ByIsolationMode     map[string]int         `json:"by_isolation_mode"`
	Metrics             []AggregateMetricUsage `json:"metrics"`
}

type TenantComponentUsage struct {
	TenantID      string        `json:"tenant_id"`
	Plan          string        `json:"plan"`
	Status        string        `json:"status"`
	IsolationMode string        `json:"isolation_mode"`
	Metrics       []MetricUsage `json:"metrics"`
}

type ComponentAggregateUsage struct {
	Component string                    `json:"component"`
	Period    string                    `json:"period"`
	Summary   ComponentAggregateSummary `json:"summary"`
	Tenants   []TenantComponentUsage    `json:"tenants"`
}
