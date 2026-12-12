package billing

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"control-plane/internal/metering"
	"control-plane/internal/subscription"
)

var (
	ErrInvalidWebhook = errors.New("invalid webhook signature or payload")
	ErrInvalidInput   = errors.New("invalid billing input")
)

// MeteringBackend defines the OpenMeter operations required by the billing orchestrator.
type MeteringBackend interface {
	CheckEntitlement(ctx context.Context, tenantID, featureKey string) (metering.EntitlementCheckResult, error)
	QueryMeterUsage(ctx context.Context, tenantID, meterSlug string, from, to time.Time) (metering.MeterUsageValue, error)
	SyncEntitlement(ctx context.Context, tenantID, featureKey string, limit float64) error
}

// KillBillBackend defines the Kill Bill operations required by the billing orchestrator.
type KillBillBackend interface {
	CreateAccount(ctx context.Context, tenantID, name, email string) (string, error)
	UpsertSubscription(ctx context.Context, kbAccountID, planName string) (string, error)
	PushUsage(ctx context.Context, rec UsageRecord) error
	ListInvoices(ctx context.Context, kbAccountID string) ([]KillBillInvoice, error)
	IssueRefund(ctx context.Context, invoiceID string, in RefundInput) (RefundResult, error)
}

// Service orchestrates OpenMeter + Kill Bill + GORM bridge state.
type Service struct {
	store         *Store
	metering      MeteringBackend
	killbill      KillBillBackend
	webhookSecret string
}

// NewService constructs a billing orchestration service.
func NewService(store *Store, m MeteringBackend, kb KillBillBackend, webhookSecret string) *Service {
	return &Service{
		store:         store,
		metering:      m,
		killbill:      kb,
		webhookSecret: webhookSecret,
	}
}

// TenantUsageResponse is returned by the Console usage BFF.
type TenantUsageResponse struct {
	TenantID string         `json:"tenant_id"`
	Meters   []MeterSummary `json:"meters"`
}

// MeterSummary describes one component's current OpenMeter usage vs entitlement limit.
type MeterSummary struct {
	Component   string  `json:"component"`
	Metric      string  `json:"metric"`
	Current     float64 `json:"current"`
	Limit       float64 `json:"limit"`
	Remaining   float64 `json:"remaining"`
	Unit        string  `json:"unit"`
	Enforcement string  `json:"enforcement"`
	Window      string  `json:"window"`
}

// GetTenantUsage queries OpenMeter Entitlements for the tenant's active meters.
func (s *Service) GetTenantUsage(ctx context.Context, tenantID, componentFilter string) (TenantUsageResponse, error) {
	if _, err := s.store.GetAccount(ctx, tenantID); err != nil && !errors.Is(err, subscription.ErrNotFound) {
		return TenantUsageResponse{}, err
	}
	var out []MeterSummary
	for _, spec := range metering.DefaultMeters() {
		if componentFilter != "" && spec.Component != componentFilter {
			continue
		}
		ent, err := s.metering.CheckEntitlement(ctx, tenantID, spec.MeterSlug)
		if err != nil {
			return TenantUsageResponse{}, err
		}
		out = append(out, MeterSummary{
			Component:   spec.Component,
			Metric:      spec.MeterSlug,
			Current:     ent.Current,
			Limit:       ent.Limit,
			Remaining:   ent.Remaining,
			Unit:        spec.Unit,
			Enforcement: ent.Enforcement,
			Window:      "MONTH",
		})
	}
	return TenantUsageResponse{TenantID: tenantID, Meters: out}, nil
}

// SyncSubscriptionResult describes the outcome of syncing a plan across Kill Bill and OpenMeter.
type SyncSubscriptionResult struct {
	TenantID               string `json:"tenant_id"`
	Component              string `json:"component"`
	Plan                   string `json:"plan"`
	Status                 string `json:"status"`
	KillBillAccountID      string `json:"killbill_account_id"`
	KillBillSubscriptionID string `json:"killbill_subscription_id"`
}

func planLimitFor(spec metering.MeterSpec, plan string) (float64, bool) {
	switch plan {
	case subscription.PlanFree:
		return spec.FreeLimit, true
	case subscription.PlanPro:
		return spec.FreeLimit * 10, true
	case subscription.PlanDedicated:
		return spec.FreeLimit * 100, true
	default:
		return 0, false
	}
}

// SyncSubscription ensures the tenant has a Kill Bill account + subscription, then syncs OpenMeter entitlements.
func (s *Service) SyncSubscription(ctx context.Context, tenantID, component, plan string) (SyncSubscriptionResult, error) {
	var targetSpec *metering.MeterSpec
	for _, spec := range metering.DefaultMeters() {
		if spec.Component == component {
			sc := spec
			targetSpec = &sc
			break
		}
	}
	if targetSpec == nil {
		return SyncSubscriptionResult{}, fmt.Errorf("%w: unknown component %q", ErrInvalidInput, component)
	}
	limit, ok := planLimitFor(*targetSpec, plan)
	if !ok {
		return SyncSubscriptionResult{}, fmt.Errorf("%w: unknown plan %q", ErrInvalidInput, plan)
	}

	acct, err := s.store.GetAccount(ctx, tenantID)
	if errors.Is(err, subscription.ErrNotFound) {
		kbAcctID, err := s.killbill.CreateAccount(ctx, tenantID, tenantID, tenantID+"@tenants.appfabric.local")
		if err != nil {
			return SyncSubscriptionResult{}, err
		}
		acct = TenantBillingAccount{
			TenantID:          tenantID,
			KillBillAccountID: kbAcctID,
			BillingStatus:     BillingStatusActive,
		}
		if err := s.store.UpsertAccount(ctx, acct); err != nil {
			return SyncSubscriptionResult{}, err
		}
	} else if err != nil {
		return SyncSubscriptionResult{}, err
	}

	// Kill Bill confirms subscription before OpenMeter entitlement is updated.
	planName := fmt.Sprintf("%s-%s-monthly", component, plan)
	kbSubID, err := s.killbill.UpsertSubscription(ctx, acct.KillBillAccountID, planName)
	if err != nil {
		return SyncSubscriptionResult{}, err
	}

	if err := s.metering.SyncEntitlement(ctx, tenantID, targetSpec.MeterSlug, limit); err != nil {
		return SyncSubscriptionResult{}, err
	}

	return SyncSubscriptionResult{
		TenantID:               tenantID,
		Component:              component,
		Plan:                   plan,
		Status:                 acct.BillingStatus,
		KillBillAccountID:      acct.KillBillAccountID,
		KillBillSubscriptionID: kbSubID,
	}, nil
}

// ListInvoices fetches invoices for a tenant from Kill Bill.
func (s *Service) ListInvoices(ctx context.Context, tenantID string) ([]KillBillInvoice, error) {
	acct, err := s.store.GetAccount(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	return s.killbill.ListInvoices(ctx, acct.KillBillAccountID)
}

// RefundInvoice issues a refund in Kill Bill for a tenant invoice (operator only).
func (s *Service) RefundInvoice(ctx context.Context, tenantID, invoiceID string, in RefundInput) (RefundResult, error) {
	if err := authorizeOperatorScope(ctx); err != nil {
		return RefundResult{}, err
	}
	if strings.TrimSpace(in.PaymentID) == "" || in.Amount <= 0 || math.IsNaN(in.Amount) || math.IsInf(in.Amount, 0) {
		return RefundResult{}, fmt.Errorf("%w: payment_id and positive amount required", ErrInvalidInput)
	}
	if strings.TrimSpace(in.Currency) == "" {
		in.Currency = "USD"
	}
	if _, err := s.store.GetAccount(ctx, tenantID); err != nil {
		return RefundResult{}, err
	}
	return s.killbill.IssueRefund(ctx, invoiceID, in)
}

// RollupResult reports the outcome of an OpenMeter -> Kill Bill rollup sync.
type RollupResult struct {
	SyncedTenants int `json:"synced_tenants"`
	RecordsPushed int `json:"records_pushed"`
}

// RunRollup queries OpenMeter usage since the last cursor and pushes idempotent usage records to Kill Bill.
func (s *Service) RunRollup(ctx context.Context, now time.Time) (RollupResult, error) {
	if err := authorizeOperatorScope(ctx); err != nil {
		return RollupResult{}, err
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	windowEnd := now.UTC().Truncate(time.Hour)
	accts, err := s.store.ListActiveAccounts(ctx)
	if err != nil {
		return RollupResult{}, err
	}

	var res RollupResult
	for _, acct := range accts {
		pushedForTenant := false
		for _, spec := range metering.DefaultMeters() {
			cur, found, err := s.store.GetRollupCursor(ctx, acct.TenantID, spec.MeterSlug)
			if err != nil {
				return res, err
			}
			from := windowEnd.Add(-24 * time.Hour)
			if found {
				if !cur.LastWindowEnd.Before(windowEnd) {
					continue
				}
				from = cur.LastWindowEnd
			}

			val, err := s.metering.QueryMeterUsage(ctx, acct.TenantID, spec.MeterSlug, from, windowEnd)
			if err != nil {
				return res, err
			}
			trackingID := fmt.Sprintf("%s:%s:%s", acct.TenantID, spec.MeterSlug, windowEnd.Format(time.RFC3339))
			if err := s.killbill.PushUsage(ctx, UsageRecord{
				SubscriptionID: acct.KillBillAccountID,
				UnitType:       spec.MeterSlug,
				TrackingID:     trackingID,
				RecordDate:     windowEnd.Format("2006-01-02"),
				Amount:         int64(math.Round(val.Value)),
			}); err != nil {
				return res, err
			}
			if err := s.store.SaveRollupCursor(ctx, BillingRollupCursor{
				TenantID:       acct.TenantID,
				MeterSlug:      spec.MeterSlug,
				LastWindowEnd:  windowEnd,
				LastTrackingID: trackingID,
			}); err != nil {
				return res, err
			}
			res.RecordsPushed++
			pushedForTenant = true
		}
		if pushedForTenant {
			res.SyncedTenants++
		}
	}
	return res, nil
}

// KillBillWebhookPayload represents a Kill Bill notification event.
type KillBillWebhookPayload struct {
	DeliveryID string `json:"delivery_id"`
	EventType  string `json:"eventType"`
	AccountID  string `json:"accountId"`
	ObjectID   string `json:"objectId"`
}

// HandleWebhook validates the shared secret, deduplicates by delivery_id, and updates tenant state.
func (s *Service) HandleWebhook(ctx context.Context, signature string, payload KillBillWebhookPayload) error {
	if s.webhookSecret != "" {
		if subtle.ConstantTimeCompare([]byte(signature), []byte(s.webhookSecret)) != 1 {
			return ErrInvalidWebhook
		}
	}
	if strings.TrimSpace(payload.DeliveryID) == "" || strings.TrimSpace(payload.EventType) == "" || strings.TrimSpace(payload.AccountID) == "" {
		return fmt.Errorf("%w: missing delivery_id, eventType, or accountId", ErrInvalidWebhook)
	}

	inserted, err := s.store.RecordWebhookDelivery(ctx, payload.DeliveryID, payload.EventType)
	if err != nil {
		return err
	}
	if !inserted {
		return nil // idempotent duplicate
	}

	opCtx := subscription.WithScope(ctx, subscription.Scope{Role: subscription.RoleOperator})
	acct, err := s.store.GetAccountByKillBillID(opCtx, payload.AccountID)
	if err != nil {
		if errors.Is(err, subscription.ErrNotFound) {
			return nil
		}
		return err
	}

	switch payload.EventType {
	case "PAYMENT_FAILED", "OVERDUE_CHANGE":
		acct.BillingStatus = BillingStatusPastDue
		if err := s.store.UpsertAccount(opCtx, acct); err != nil {
			return err
		}
	case "SUBSCRIPTION_CANCEL":
		acct.BillingStatus = BillingStatusSuspended
		if err := s.store.UpsertAccount(opCtx, acct); err != nil {
			return err
		}
		for _, spec := range metering.DefaultMeters() {
			_ = s.metering.SyncEntitlement(opCtx, acct.TenantID, spec.MeterSlug, 0)
		}
	case "PAYMENT_SUCCESS", "REFUND_SUCCESS":
		acct.BillingStatus = BillingStatusActive
		if err := s.store.UpsertAccount(opCtx, acct); err != nil {
			return err
		}
	}
	return nil
}
