package subscription

import (
	"context"
	"errors"
	"testing"
	"time"
)

type stubTenantChecker struct {
	tenants map[string]bool
}

func (s stubTenantChecker) Exists(_ context.Context, id string) bool {
	return s.tenants[id]
}

func newTestService(ids ...string) *Service {
	m := make(map[string]bool, len(ids))
	for _, id := range ids {
		m[id] = true
	}
	return NewService(NewMemoryStore(stubTenantChecker{tenants: m}))
}

func TestCatalogAndPlanLimits(t *testing.T) {
	svc := newTestService("t1")
	opCtx := WithScope(context.Background(), Scope{Role: RoleOperator})
	tenantCtx := WithScope(context.Background(), Scope{Role: RoleTenant, TenantID: "t1"})

	comps, err := svc.ListComponents(opCtx)
	if err != nil {
		t.Fatalf("ListComponents: %v", err)
	}
	if len(comps) != 4 {
		t.Fatalf("expected 4 components, got %d", len(comps))
	}

	defaults := map[string]int64{
		"iam":      comps[0].Plans[PlanFree]["users_count"].Limit,
		"database": comps[1].Plans[PlanFree]["storage_mb"].Limit,
		"storage":  comps[2].Plans[PlanFree]["storage_mb"].Limit,
		"events":   comps[3].Plans[PlanFree]["monthly_events"].Limit,
	}
	if defaults["iam"] != 30 || defaults["database"] != 500 || defaults["storage"] != 1024 || defaults["events"] != 10000 {
		t.Fatalf("unexpected Phase 0 defaults: %+v", defaults)
	}

	// Non-operator cannot mutate plan defaults.
	if _, err := svc.UpdatePlanLimits(tenantCtx, "iam", PlanFree, UpdatePlanLimitsInput{
		Metrics: map[string]MetricSpec{
			"users_count": {Limit: 50, Unit: "count", Period: PeriodNone, Enforcement: EnforcementHardBlock},
		},
	}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden for tenant role, got %v", err)
	}

	updated, err := svc.UpdatePlanLimits(opCtx, "iam", PlanFree, UpdatePlanLimitsInput{
		Metrics: map[string]MetricSpec{
			"users_count": {Limit: 50, Unit: "count", Period: PeriodNone, Enforcement: EnforcementHardBlock},
		},
	})
	if err != nil {
		t.Fatalf("UpdatePlanLimits: %v", err)
	}
	if updated["users_count"].Limit != 50 {
		t.Fatalf("expected updated limit 50, got %d", updated["users_count"].Limit)
	}
}

func TestComponentSubscriptionsLifecycle(t *testing.T) {
	svc := newTestService("t1", "t2")
	opCtx := WithScope(context.Background(), Scope{Role: RoleOperator})
	t1Ctx := WithScope(context.Background(), Scope{Role: RoleTenant, TenantID: "t1"})

	// Tenant self-service subscribe to database pro.
	sub, created, err := svc.UpsertSubscription(t1Ctx, "t1", "database", UpsertSubscriptionInput{
		Plan:          PlanPro,
		Status:        StatusActive,
		IsolationMode: IsolationSharedPool,
	})
	if err != nil || !created {
		t.Fatalf("UpsertSubscription create: created=%v err=%v", created, err)
	}
	if sub.Plan != PlanPro || sub.EffectiveLimits["storage_mb"].Limit != 20480 {
		t.Fatalf("unexpected subscription: %+v", sub)
	}

	// Tenant cannot self-assign dedicated tier.
	if _, _, err := svc.UpsertSubscription(t1Ctx, "t1", "iam", UpsertSubscriptionInput{
		Plan:          PlanDedicated,
		IsolationMode: IsolationDedicated,
	}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden for tenant dedicated tier, got %v", err)
	}

	// Cross-tenant read blocked at store boundary.
	if _, err := svc.ListSubscriptions(t1Ctx, "t2"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden for cross-tenant read, got %v", err)
	}

	// Cancel subscription preserves record with status=cancelled.
	cancelled, err := svc.CancelSubscription(opCtx, "t1", "database")
	if err != nil {
		t.Fatalf("CancelSubscription: %v", err)
	}
	if cancelled.Status != StatusCancelled {
		t.Fatalf("expected cancelled status, got %s", cancelled.Status)
	}
}

func TestTenantLimitOverrides(t *testing.T) {
	svc := newTestService("t1", "t2")
	opCtx := WithScope(context.Background(), Scope{Role: RoleOperator})

	if err := svc.EnrollDefault(context.Background(), "t1"); err != nil {
		t.Fatalf("EnrollDefault t1: %v", err)
	}
	if err := svc.EnrollDefault(context.Background(), "t2"); err != nil {
		t.Fatalf("EnrollDefault t2: %v", err)
	}

	sub1, _, err := svc.UpsertSubscription(opCtx, "t1", "iam", UpsertSubscriptionInput{
		Plan:          PlanFree,
		Status:        StatusActive,
		IsolationMode: IsolationSharedPool,
		LimitOverrides: map[string]LimitOverride{
			"users_count": {Limit: 100, Enforcement: EnforcementSoftWarn},
		},
	})
	if err != nil {
		t.Fatalf("UpsertSubscription override: %v", err)
	}
	if sub1.EffectiveLimits["users_count"].Limit != 100 || sub1.EffectiveLimits["users_count"].Source != "tenant_override" {
		t.Fatalf("expected tenant_override 100, got %+v", sub1.EffectiveLimits["users_count"])
	}

	// t2 must remain at plan_default 30.
	subs2, err := svc.ListSubscriptions(opCtx, "t2")
	if err != nil || len(subs2) != 1 {
		t.Fatalf("ListSubscriptions t2: %v", err)
	}
	if subs2[0].EffectiveLimits["users_count"].Limit != 30 || subs2[0].EffectiveLimits["users_count"].Source != "plan_default" {
		t.Fatalf("t2 limit mutated unexpectedly: %+v", subs2[0].EffectiveLimits["users_count"])
	}
}

func TestUsageIngestionIdempotency(t *testing.T) {
	svc := newTestService("t1")
	opCtx := WithScope(context.Background(), Scope{Role: RoleOperator})
	compCtx := WithScope(context.Background(), Scope{Role: RoleComponent})

	_, _, err := svc.UpsertSubscription(opCtx, "t1", "events", UpsertSubscriptionInput{
		Plan:   PlanFree,
		Status: StatusActive,
	})
	if err != nil {
		t.Fatalf("subscribe events: %v", err)
	}
	_, _, err = svc.UpsertSubscription(opCtx, "t1", "iam", UpsertSubscriptionInput{
		Plan:   PlanFree,
		Status: StatusActive,
	})
	if err != nil {
		t.Fatalf("subscribe iam: %v", err)
	}

	occurred := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	res1, err := svc.RecordUsage(compCtx, "t1", RecordUsageInput{
		Component:      "events",
		Metric:         "monthly_events",
		Mode:           ModeDelta,
		Value:          250,
		IdempotencyKey: "evt-001",
		OccurredAt:     &occurred,
	})
	if err != nil || res1.Current != 250 || res1.Deduplicated {
		t.Fatalf("first delta record unexpected: res=%+v err=%v", res1, err)
	}

	// Replay with identical key and payload -> deduplicated=true, counter unchanged.
	res2, err := svc.RecordUsage(compCtx, "t1", RecordUsageInput{
		Component:      "events",
		Metric:         "monthly_events",
		Mode:           ModeDelta,
		Value:          250,
		IdempotencyKey: "evt-001",
		OccurredAt:     &occurred,
	})
	if err != nil || !res2.Deduplicated || res2.Current != 250 {
		t.Fatalf("replay unexpected: res=%+v err=%v", res2, err)
	}

	// Replay with different payload -> ErrConflict.
	if _, err := svc.RecordUsage(compCtx, "t1", RecordUsageInput{
		Component:      "events",
		Metric:         "monthly_events",
		Mode:           ModeDelta,
		Value:          500,
		IdempotencyKey: "evt-001",
	}); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict, got %v", err)
	}

	// Gauge mode on iam users_count.
	gRes, err := svc.RecordUsage(compCtx, "t1", RecordUsageInput{
		Component:      "iam",
		Metric:         "users_count",
		Mode:           ModeGauge,
		Value:          14,
		IdempotencyKey: "iam-snap-1",
	})
	if err != nil || gRes.Current != 14 || gRes.Remaining != 16 {
		t.Fatalf("gauge record unexpected: res=%+v err=%v", gRes, err)
	}
}

func TestComponentLevelUsageAggregation(t *testing.T) {
	svc := newTestService("t1", "t2")
	opCtx := WithScope(context.Background(), Scope{Role: RoleOperator})
	compCtx := WithScope(context.Background(), Scope{Role: RoleComponent})
	t1Ctx := WithScope(context.Background(), Scope{Role: RoleTenant, TenantID: "t1"})

	_, _, _ = svc.UpsertSubscription(opCtx, "t1", "iam", UpsertSubscriptionInput{Plan: PlanFree, Status: StatusActive})
	_, _, _ = svc.UpsertSubscription(opCtx, "t2", "iam", UpsertSubscriptionInput{Plan: PlanPro, Status: StatusActive})

	_, _ = svc.RecordUsage(compCtx, "t1", RecordUsageInput{
		Component: "iam", Metric: "users_count", Mode: ModeGauge, Value: 10, IdempotencyKey: "k1",
	})
	_, _ = svc.RecordUsage(compCtx, "t2", RecordUsageInput{
		Component: "iam", Metric: "users_count", Mode: ModeGauge, Value: 45, IdempotencyKey: "k2",
	})

	// Non-operator rejected.
	if _, err := svc.GetComponentUsage(t1Ctx, "iam", ""); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden for tenant role, got %v", err)
	}

	agg, err := svc.GetComponentUsage(opCtx, "iam", "")
	if err != nil {
		t.Fatalf("GetComponentUsage: %v", err)
	}
	if agg.Summary.TotalSubscriptions != 2 || agg.Summary.ActiveSubscriptions != 2 || len(agg.Tenants) != 2 {
		t.Fatalf("unexpected aggregate summary: %+v", agg.Summary)
	}
	var totalUsers int64
	for _, m := range agg.Summary.Metrics {
		if m.Metric == "users_count" {
			totalUsers = m.TotalCurrent
		}
	}
	if totalUsers != 55 {
		t.Fatalf("expected total users_count=55, got %d", totalUsers)
	}
}
