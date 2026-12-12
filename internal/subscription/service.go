package subscription

import "context"

type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) ListComponents(ctx context.Context) ([]Component, error) {
	return s.store.ListComponents(ctx)
}

func (s *Service) UpdatePlanLimits(ctx context.Context, component, plan string, in UpdatePlanLimitsInput) (map[string]MetricSpec, error) {
	return s.store.UpdatePlanLimits(ctx, component, plan, in)
}

func (s *Service) ListSubscriptions(ctx context.Context, tenantID string) ([]Subscription, error) {
	return s.store.ListSubscriptions(ctx, tenantID)
}

func (s *Service) UpsertSubscription(ctx context.Context, tenantID, component string, in UpsertSubscriptionInput) (Subscription, bool, error) {
	return s.store.UpsertSubscription(ctx, tenantID, component, in)
}

func (s *Service) CancelSubscription(ctx context.Context, tenantID, component string) (Subscription, error) {
	return s.store.CancelSubscription(ctx, tenantID, component)
}

func (s *Service) RecordUsage(ctx context.Context, tenantID string, in RecordUsageInput) (RecordUsageResult, error) {
	return s.store.RecordUsage(ctx, tenantID, in)
}

func (s *Service) GetTenantUsage(ctx context.Context, tenantID, componentFilter, period string) (TenantUsageSummary, error) {
	return s.store.GetTenantUsage(ctx, tenantID, componentFilter, period)
}

func (s *Service) CheckUsage(ctx context.Context, tenantID string, in UsageCheckInput) (UsageCheckResult, error) {
	return s.store.CheckUsage(ctx, tenantID, in)
}

func (s *Service) GetComponentUsage(ctx context.Context, component, period string) (ComponentAggregateUsage, error) {
	return s.store.GetComponentUsage(ctx, component, period)
}

// EnrollDefault subscribes a newly created tenant to IAM free/shared_pool.
func (s *Service) EnrollDefault(ctx context.Context, tenantID string) error {
	opCtx := WithScope(ctx, Scope{Role: RoleOperator})
	_, _, err := s.store.UpsertSubscription(opCtx, tenantID, "iam", UpsertSubscriptionInput{
		Plan:          PlanFree,
		Status:        StatusActive,
		IsolationMode: IsolationSharedPool,
	})
	return err
}
