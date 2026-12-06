package subscription

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"
)

type TenantChecker interface {
	Exists(ctx context.Context, tenantID string) bool
}

type Store interface {
	ListComponents(ctx context.Context) ([]Component, error)
	UpdatePlanLimits(ctx context.Context, component, plan string, in UpdatePlanLimitsInput) (map[string]MetricSpec, error)
	ListSubscriptions(ctx context.Context, tenantID string) ([]Subscription, error)
	UpsertSubscription(ctx context.Context, tenantID, component string, in UpsertSubscriptionInput) (Subscription, bool, error)
	CancelSubscription(ctx context.Context, tenantID, component string) (Subscription, error)
	RecordUsage(ctx context.Context, tenantID string, in RecordUsageInput) (RecordUsageResult, error)
	GetTenantUsage(ctx context.Context, tenantID, componentFilter, period string) (TenantUsageSummary, error)
	CheckUsage(ctx context.Context, tenantID string, in UsageCheckInput) (UsageCheckResult, error)
	GetComponentUsage(ctx context.Context, component, period string) (ComponentAggregateUsage, error)
}

type subKey struct {
	tenantID  string
	component string
}

type counterKey struct {
	tenantID  string
	component string
	metric    string
	periodKey string
}

type idempKey struct {
	tenantID string
	key      string
}

type idempRecord struct {
	requestHash   string
	recordedValue int64
	periodKey     string
}

type MemoryStore struct {
	mu            sync.RWMutex
	tenantChecker TenantChecker
	catalog       map[string]Component
	subs          map[subKey]Subscription
	counters      map[counterKey]int64
	idempotency   map[idempKey]idempRecord
}

func NewMemoryStore(checker TenantChecker) *MemoryStore {
	return &MemoryStore{
		tenantChecker: checker,
		catalog:       defaultCatalog(),
		subs:          make(map[subKey]Subscription),
		counters:      make(map[counterKey]int64),
		idempotency:   make(map[idempKey]idempRecord),
	}
}

func defaultCatalog() map[string]Component {
	return map[string]Component{
		"iam": {
			ID:             "iam",
			Name:           "Identity & Access Management",
			IsolationModes: []string{IsolationSharedPool, IsolationDedicated},
			Plans: map[string]map[string]MetricSpec{
				PlanFree: {
					"users_count":   {Limit: 30, Unit: "count", Period: PeriodNone, Enforcement: EnforcementHardBlock},
					"clients_count": {Limit: 5, Unit: "count", Period: PeriodNone, Enforcement: EnforcementHardBlock},
				},
				PlanPro: {
					"users_count":   {Limit: 5000, Unit: "count", Period: PeriodNone, Enforcement: EnforcementHardBlock},
					"clients_count": {Limit: 50, Unit: "count", Period: PeriodNone, Enforcement: EnforcementHardBlock},
				},
				PlanDedicated: {
					"users_count":   {Limit: -1, Unit: "count", Period: PeriodNone, Enforcement: EnforcementSoftWarn},
					"clients_count": {Limit: -1, Unit: "count", Period: PeriodNone, Enforcement: EnforcementSoftWarn},
				},
			},
		},
		"database": {
			ID:             "database",
			Name:           "Managed Postgres (RLS)",
			IsolationModes: []string{IsolationSharedPool, IsolationDedicated},
			Plans: map[string]map[string]MetricSpec{
				PlanFree:      {"storage_mb": {Limit: 500, Unit: "mb", Period: PeriodNone, Enforcement: EnforcementHardBlock}},
				PlanPro:       {"storage_mb": {Limit: 20480, Unit: "mb", Period: PeriodNone, Enforcement: EnforcementSoftWarn}},
				PlanDedicated: {"storage_mb": {Limit: -1, Unit: "mb", Period: PeriodNone, Enforcement: EnforcementSoftWarn}},
			},
		},
		"storage": {
			ID:             "storage",
			Name:           "Object & Blob Storage",
			IsolationModes: []string{IsolationSharedPool, IsolationDedicated},
			Plans: map[string]map[string]MetricSpec{
				PlanFree:      {"storage_mb": {Limit: 1024, Unit: "mb", Period: PeriodNone, Enforcement: EnforcementHardBlock}},
				PlanPro:       {"storage_mb": {Limit: 102400, Unit: "mb", Period: PeriodNone, Enforcement: EnforcementSoftWarn}},
				PlanDedicated: {"storage_mb": {Limit: -1, Unit: "mb", Period: PeriodNone, Enforcement: EnforcementSoftWarn}},
			},
		},
		"events": {
			ID:             "events",
			Name:           "Audit & Tenant Event Log",
			IsolationModes: []string{IsolationSharedPool, IsolationDedicated},
			Plans: map[string]map[string]MetricSpec{
				PlanFree:      {"monthly_events": {Limit: 10000, Unit: "events", Period: PeriodMonthly, Enforcement: EnforcementHardBlock}},
				PlanPro:       {"monthly_events": {Limit: 1000000, Unit: "events", Period: PeriodMonthly, Enforcement: EnforcementSoftWarn}},
				PlanDedicated: {"monthly_events": {Limit: -1, Unit: "events", Period: PeriodMonthly, Enforcement: EnforcementSoftWarn}},
			},
		},
	}
}

func verifyTenantScope(ctx context.Context, tenantID string, allowedRoles ...ActorRole) (Scope, error) {
	scope, ok := ScopeFromContext(ctx)
	if !ok {
		return Scope{}, ErrUnauthorized
	}
	roleOK := false
	for _, r := range allowedRoles {
		if scope.Role == r {
			roleOK = true
			break
		}
	}
	if !roleOK {
		return Scope{}, ErrForbidden
	}
	if scope.Role == RoleTenant && (scope.TenantID == "" || scope.TenantID != tenantID) {
		return Scope{}, ErrForbidden
	}
	return scope, nil
}

func (s *MemoryStore) ensureTenantExists(ctx context.Context, tenantID string) error {
	if strings.TrimSpace(tenantID) == "" {
		return ErrNotFound
	}
	if s.tenantChecker != nil && !s.tenantChecker.Exists(ctx, tenantID) {
		return ErrNotFound
	}
	return nil
}

func (s *MemoryStore) ListComponents(ctx context.Context) ([]Component, error) {
	if _, err := verifyTenantScope(ctx, "", RoleOperator, RoleTenant, RoleComponent); err != nil {
		// RoleTenant without tenantID is fine for global catalog read.
		scope, ok := ScopeFromContext(ctx)
		if !ok {
			return nil, ErrUnauthorized
		}
		if scope.Role != RoleOperator && scope.Role != RoleTenant {
			return nil, ErrForbidden
		}
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	order := []string{"iam", "database", "storage", "events"}
	out := make([]Component, 0, len(s.catalog))
	for _, id := range order {
		if c, ok := s.catalog[id]; ok {
			out = append(out, cloneComponent(c))
		}
	}
	return out, nil
}

func (s *MemoryStore) UpdatePlanLimits(ctx context.Context, component, plan string, in UpdatePlanLimitsInput) (map[string]MetricSpec, error) {
	scope, ok := ScopeFromContext(ctx)
	if !ok {
		return nil, ErrUnauthorized
	}
	if scope.Role != RoleOperator {
		return nil, ErrForbidden
	}
	if len(in.Metrics) == 0 {
		return nil, ErrInvalidInput
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	comp, ok := s.catalog[component]
	if !ok {
		return nil, ErrNotFound
	}
	planMetrics, ok := comp.Plans[plan]
	if !ok {
		return nil, ErrNotFound
	}

	for metricName, spec := range in.Metrics {
		if _, exists := planMetrics[metricName]; !exists {
			return nil, ErrInvalidInput
		}
		if !validMetricSpec(spec) {
			return nil, ErrInvalidInput
		}
	}
	for metricName, spec := range in.Metrics {
		planMetrics[metricName] = spec
	}

	// Recompute effective limits on existing subscriptions for this component/plan.
	for k, sub := range s.subs {
		if k.component == component && sub.Plan == plan {
			sub.EffectiveLimits = computeEffectiveLimits(comp, sub.Plan, sub.LimitOverrides)
			s.subs[k] = sub
		}
	}

	out := make(map[string]MetricSpec, len(planMetrics))
	for k, v := range planMetrics {
		out[k] = v
	}
	return out, nil
}

func (s *MemoryStore) ListSubscriptions(ctx context.Context, tenantID string) ([]Subscription, error) {
	if _, err := verifyTenantScope(ctx, tenantID, RoleOperator, RoleTenant); err != nil {
		return nil, err
	}
	if err := s.ensureTenantExists(ctx, tenantID); err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	var out []Subscription
	for k, sub := range s.subs {
		if k.tenantID == tenantID {
			out = append(out, cloneSubscription(sub))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Component < out[j].Component })
	return out, nil
}

func (s *MemoryStore) UpsertSubscription(ctx context.Context, tenantID, component string, in UpsertSubscriptionInput) (Subscription, bool, error) {
	scope, err := verifyTenantScope(ctx, tenantID, RoleOperator, RoleTenant)
	if err != nil {
		return Subscription{}, false, err
	}
	if err := s.ensureTenantExists(ctx, tenantID); err != nil {
		return Subscription{}, false, err
	}

	if in.Plan == "" {
		in.Plan = PlanFree
	}
	if in.Status == "" {
		in.Status = StatusActive
	}
	if in.IsolationMode == "" {
		if in.Plan == PlanDedicated {
			in.IsolationMode = IsolationDedicated
		} else {
			in.IsolationMode = IsolationSharedPool
		}
	}

	if scope.Role == RoleTenant {
		if len(in.LimitOverrides) > 0 || in.Plan == PlanDedicated || in.IsolationMode == IsolationDedicated {
			return Subscription{}, false, ErrForbidden
		}
	}

	if !validPlan(in.Plan) || !validStatus(in.Status) || !validIsolation(in.IsolationMode) {
		return Subscription{}, false, ErrInvalidInput
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	comp, ok := s.catalog[component]
	if !ok {
		return Subscription{}, false, ErrNotFound
	}
	planMetrics := comp.Plans[in.Plan]
	for metricName, ov := range in.LimitOverrides {
		if _, exists := planMetrics[metricName]; !exists {
			return Subscription{}, false, ErrInvalidInput
		}
		if ov.Limit < -1 {
			return Subscription{}, false, ErrInvalidInput
		}
		if ov.Enforcement != "" && ov.Enforcement != EnforcementHardBlock && ov.Enforcement != EnforcementSoftWarn {
			return Subscription{}, false, ErrInvalidInput
		}
	}

	now := time.Now().UTC()
	key := subKey{tenantID: tenantID, component: component}
	existing, exists := s.subs[key]

	createdAt := now
	if exists {
		createdAt = existing.CreatedAt
	}

	overrides := make(map[string]LimitOverride, len(in.LimitOverrides))
	for k, v := range in.LimitOverrides {
		overrides[k] = v
	}

	sub := Subscription{
		TenantID:        tenantID,
		Component:       component,
		Plan:            in.Plan,
		Status:          in.Status,
		IsolationMode:   in.IsolationMode,
		LimitOverrides:  overrides,
		EffectiveLimits: computeEffectiveLimits(comp, in.Plan, overrides),
		CreatedAt:       createdAt,
		UpdatedAt:       now,
	}
	s.subs[key] = sub
	return cloneSubscription(sub), !exists, nil
}

func (s *MemoryStore) CancelSubscription(ctx context.Context, tenantID, component string) (Subscription, error) {
	if _, err := verifyTenantScope(ctx, tenantID, RoleOperator, RoleTenant); err != nil {
		return Subscription{}, err
	}
	if err := s.ensureTenantExists(ctx, tenantID); err != nil {
		return Subscription{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	key := subKey{tenantID: tenantID, component: component}
	sub, ok := s.subs[key]
	if !ok {
		return Subscription{}, ErrNotFound
	}
	sub.Status = StatusCancelled
	sub.UpdatedAt = time.Now().UTC()
	s.subs[key] = sub
	return cloneSubscription(sub), nil
}

func (s *MemoryStore) RecordUsage(ctx context.Context, tenantID string, in RecordUsageInput) (RecordUsageResult, error) {
	if _, err := verifyTenantScope(ctx, tenantID, RoleOperator, RoleComponent); err != nil {
		return RecordUsageResult{}, err
	}
	if err := s.ensureTenantExists(ctx, tenantID); err != nil {
		return RecordUsageResult{}, err
	}

	idem := strings.TrimSpace(in.IdempotencyKey)
	if idem == "" || len(idem) > 128 || in.Value < 0 || (in.Mode != ModeDelta && in.Mode != ModeGauge) {
		return RecordUsageResult{}, ErrInvalidInput
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	comp, ok := s.catalog[in.Component]
	if !ok {
		return RecordUsageResult{}, ErrNotFound
	}
	sub, ok := s.subs[subKey{tenantID: tenantID, component: in.Component}]
	if !ok {
		return RecordUsageResult{}, ErrNotFound
	}
	eff, ok := sub.EffectiveLimits[in.Metric]
	if !ok {
		return RecordUsageResult{}, ErrInvalidInput
	}

	if (eff.Period == PeriodMonthly && in.Mode != ModeDelta) || (eff.Period == PeriodNone && in.Mode != ModeGauge) {
		return RecordUsageResult{}, ErrInvalidInput
	}

	// Ensure component is valid in catalog.
	_ = comp

	now := time.Now().UTC()
	if in.OccurredAt != nil {
		now = in.OccurredAt.UTC()
	}
	pKey := "global"
	if eff.Period == PeriodMonthly {
		pKey = now.Format("2006-01")
	}

	reqHash := hashUsageRequest(in.Component, in.Metric, in.Mode, in.Value)
	iKey := idempKey{tenantID: tenantID, key: idem}
	if prev, seen := s.idempotency[iKey]; seen {
		if prev.requestHash != reqHash {
			return RecordUsageResult{}, ErrConflict
		}
		return RecordUsageResult{
			TenantID:     tenantID,
			Component:    in.Component,
			Metric:       in.Metric,
			PeriodKey:    prev.periodKey,
			Current:      prev.recordedValue,
			Limit:        eff.Limit,
			Remaining:    calcRemaining(eff.Limit, prev.recordedValue),
			Deduplicated: true,
		}, nil
	}

	cKey := counterKey{
		tenantID:  tenantID,
		component: in.Component,
		metric:    in.Metric,
		periodKey: pKey,
	}
	var updated int64
	if in.Mode == ModeDelta {
		updated = s.counters[cKey] + in.Value
	} else {
		updated = in.Value
	}
	s.counters[cKey] = updated
	s.idempotency[iKey] = idempRecord{
		requestHash:   reqHash,
		recordedValue: updated,
		periodKey:     pKey,
	}

	return RecordUsageResult{
		TenantID:     tenantID,
		Component:    in.Component,
		Metric:       in.Metric,
		PeriodKey:    pKey,
		Current:      updated,
		Limit:        eff.Limit,
		Remaining:    calcRemaining(eff.Limit, updated),
		Deduplicated: false,
	}, nil
}

func (s *MemoryStore) GetTenantUsage(ctx context.Context, tenantID, componentFilter, period string) (TenantUsageSummary, error) {
	if _, err := verifyTenantScope(ctx, tenantID, RoleOperator, RoleTenant); err != nil {
		return TenantUsageSummary{}, err
	}
	if err := s.ensureTenantExists(ctx, tenantID); err != nil {
		return TenantUsageSummary{}, err
	}

	if period == "" {
		period = time.Now().UTC().Format("2006-01")
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	if componentFilter != "" {
		if _, ok := s.catalog[componentFilter]; !ok {
			return TenantUsageSummary{}, ErrNotFound
		}
	}

	var subs []Subscription
	for k, sub := range s.subs {
		if k.tenantID != tenantID {
			continue
		}
		if componentFilter != "" && k.component != componentFilter {
			continue
		}
		subs = append(subs, sub)
	}
	sort.Slice(subs, func(i, j int) bool { return subs[i].Component < subs[j].Component })

	comps := make([]ComponentUsageSummary, 0, len(subs))
	for _, sub := range subs {
		metrics := s.buildMetricUsagesLocked(tenantID, sub, period)
		comps = append(comps, ComponentUsageSummary{
			Component:     sub.Component,
			Plan:          sub.Plan,
			Status:        sub.Status,
			IsolationMode: sub.IsolationMode,
			Metrics:       metrics,
		})
	}

	return TenantUsageSummary{
		TenantID:   tenantID,
		Period:     period,
		Components: comps,
	}, nil
}

func (s *MemoryStore) CheckUsage(ctx context.Context, tenantID string, in UsageCheckInput) (UsageCheckResult, error) {
	if _, err := verifyTenantScope(ctx, tenantID, RoleOperator, RoleComponent, RoleTenant); err != nil {
		return UsageCheckResult{}, err
	}
	if err := s.ensureTenantExists(ctx, tenantID); err != nil {
		return UsageCheckResult{}, err
	}
	if in.RequestedDelta < 0 {
		return UsageCheckResult{}, ErrInvalidInput
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	if _, ok := s.catalog[in.Component]; !ok {
		return UsageCheckResult{}, ErrNotFound
	}
	sub, ok := s.subs[subKey{tenantID: tenantID, component: in.Component}]
	if !ok {
		return UsageCheckResult{}, ErrNotFound
	}
	eff, ok := sub.EffectiveLimits[in.Metric]
	if !ok {
		return UsageCheckResult{}, ErrInvalidInput
	}

	pKey := "global"
	if eff.Period == PeriodMonthly {
		pKey = time.Now().UTC().Format("2006-01")
	}
	current := s.counters[counterKey{
		tenantID:  tenantID,
		component: in.Component,
		metric:    in.Metric,
		periodKey: pKey,
	}]
	projected := current + in.RequestedDelta

	res := UsageCheckResult{
		Enforcement: eff.Enforcement,
		Status:      sub.Status,
		Current:     current,
		Projected:   projected,
		Limit:       eff.Limit,
		Remaining:   calcRemaining(eff.Limit, current),
	}

	if sub.Status != StatusActive {
		res.Allowed = false
		res.Reason = "subscription_inactive"
		return res, nil
	}
	if eff.Limit == -1 {
		res.Allowed = true
		res.Remaining = -1
		res.Reason = "unlimited"
		return res, nil
	}
	if projected > eff.Limit {
		if eff.Enforcement == EnforcementSoftWarn {
			res.Allowed = true
			res.Warning = true
			res.Reason = "soft_limit_exceeded"
			return res, nil
		}
		res.Allowed = false
		res.Reason = "quota_exceeded"
		return res, nil
	}

	res.Allowed = true
	res.Reason = "within_limit"
	return res, nil
}

func (s *MemoryStore) GetComponentUsage(ctx context.Context, component, period string) (ComponentAggregateUsage, error) {
	scope, ok := ScopeFromContext(ctx)
	if !ok {
		return ComponentAggregateUsage{}, ErrUnauthorized
	}
	if scope.Role != RoleOperator {
		return ComponentAggregateUsage{}, ErrForbidden
	}
	if period == "" {
		period = time.Now().UTC().Format("2006-01")
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	comp, ok := s.catalog[component]
	if !ok {
		return ComponentAggregateUsage{}, ErrNotFound
	}

	var subs []Subscription
	for k, sub := range s.subs {
		if k.component == component {
			subs = append(subs, sub)
		}
	}
	sort.Slice(subs, func(i, j int) bool { return subs[i].TenantID < subs[j].TenantID })

	byPlan := map[string]int{PlanFree: 0, PlanPro: 0, PlanDedicated: 0}
	byIso := map[string]int{IsolationSharedPool: 0, IsolationDedicated: 0}
	activeCount := 0

	metricTotals := make(map[string]int64)
	metricSpecs := comp.Plans[PlanFree]
	var metricNames []string
	for m := range metricSpecs {
		metricNames = append(metricNames, m)
	}
	sort.Strings(metricNames)

	tenantsOut := make([]TenantComponentUsage, 0, len(subs))
	for _, sub := range subs {
		if sub.Status == StatusActive {
			activeCount++
		}
		byPlan[sub.Plan]++
		byIso[sub.IsolationMode]++

		mUsages := s.buildMetricUsagesLocked(sub.TenantID, sub, period)
		for _, mu := range mUsages {
			metricTotals[mu.Metric] += mu.Current
		}
		tenantsOut = append(tenantsOut, TenantComponentUsage{
			TenantID:      sub.TenantID,
			Plan:          sub.Plan,
			Status:        sub.Status,
			IsolationMode: sub.IsolationMode,
			Metrics:       mUsages,
		})
	}

	aggMetrics := make([]AggregateMetricUsage, 0, len(metricNames))
	for _, m := range metricNames {
		spec := metricSpecs[m]
		aggMetrics = append(aggMetrics, AggregateMetricUsage{
			Metric:       m,
			Unit:         spec.Unit,
			Period:       spec.Period,
			TotalCurrent: metricTotals[m],
		})
	}

	return ComponentAggregateUsage{
		Component: component,
		Period:    period,
		Summary: ComponentAggregateSummary{
			TotalSubscriptions:  len(subs),
			ActiveSubscriptions: activeCount,
			ByPlan:              byPlan,
			ByIsolationMode:     byIso,
			Metrics:             aggMetrics,
		},
		Tenants: tenantsOut,
	}, nil
}

func (s *MemoryStore) buildMetricUsagesLocked(tenantID string, sub Subscription, period string) []MetricUsage {
	names := make([]string, 0, len(sub.EffectiveLimits))
	for m := range sub.EffectiveLimits {
		names = append(names, m)
	}
	sort.Strings(names)

	out := make([]MetricUsage, 0, len(names))
	for _, m := range names {
		eff := sub.EffectiveLimits[m]
		pKey := "global"
		if eff.Period == PeriodMonthly {
			pKey = period
		}
		cur := s.counters[counterKey{
			tenantID:  tenantID,
			component: sub.Component,
			metric:    m,
			periodKey: pKey,
		}]
		rem := calcRemaining(eff.Limit, cur)
		pct := 0.0
		if eff.Limit > 0 {
			pct = math.Round((float64(cur)/float64(eff.Limit))*10000) / 100
		}
		out = append(out, MetricUsage{
			Metric:      m,
			Unit:        eff.Unit,
			Period:      eff.Period,
			Current:     cur,
			Limit:       eff.Limit,
			Remaining:   rem,
			PercentUsed: pct,
			Enforcement: eff.Enforcement,
			Source:      eff.Source,
		})
	}
	return out
}

func computeEffectiveLimits(comp Component, plan string, overrides map[string]LimitOverride) map[string]EffectiveLimit {
	base := comp.Plans[plan]
	out := make(map[string]EffectiveLimit, len(base))
	for m, spec := range base {
		eff := EffectiveLimit{
			Limit:       spec.Limit,
			Unit:        spec.Unit,
			Period:      spec.Period,
			Enforcement: spec.Enforcement,
			Source:      "plan_default",
		}
		if ov, ok := overrides[m]; ok {
			eff.Limit = ov.Limit
			if ov.Enforcement != "" {
				eff.Enforcement = ov.Enforcement
			}
			eff.Source = "tenant_override"
		}
		out[m] = eff
	}
	return out
}

func calcRemaining(limit, current int64) int64 {
	if limit == -1 {
		return -1
	}
	if current >= limit {
		return 0
	}
	return limit - current
}

func hashUsageRequest(component, metric, mode string, value int64) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%s|%d", component, metric, mode, value)))
	return hex.EncodeToString(sum[:])
}

func validMetricSpec(spec MetricSpec) bool {
	if spec.Limit < -1 {
		return false
	}
	if spec.Unit != "count" && spec.Unit != "mb" && spec.Unit != "events" {
		return false
	}
	if spec.Period != PeriodNone && spec.Period != PeriodMonthly {
		return false
	}
	if spec.Enforcement != EnforcementHardBlock && spec.Enforcement != EnforcementSoftWarn {
		return false
	}
	return true
}

func validPlan(p string) bool {
	return p == PlanFree || p == PlanPro || p == PlanDedicated
}

func validStatus(st string) bool {
	return st == StatusActive || st == StatusSuspended || st == StatusCancelled
}

func validIsolation(iso string) bool {
	return iso == IsolationSharedPool || iso == IsolationDedicated
}

func cloneComponent(c Component) Component {
	out := Component{
		ID:             c.ID,
		Name:           c.Name,
		IsolationModes: append([]string(nil), c.IsolationModes...),
		Plans:          make(map[string]map[string]MetricSpec, len(c.Plans)),
	}
	for p, metrics := range c.Plans {
		mCopy := make(map[string]MetricSpec, len(metrics))
		for k, v := range metrics {
			mCopy[k] = v
		}
		out.Plans[p] = mCopy
	}
	return out
}

func cloneSubscription(sub Subscription) Subscription {
	out := sub
	out.LimitOverrides = make(map[string]LimitOverride, len(sub.LimitOverrides))
	for k, v := range sub.LimitOverrides {
		out.LimitOverrides[k] = v
	}
	out.EffectiveLimits = make(map[string]EffectiveLimit, len(sub.EffectiveLimits))
	for k, v := range sub.EffectiveLimits {
		out.EffectiveLimits[k] = v
	}
	return out
}
