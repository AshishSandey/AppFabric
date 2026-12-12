package billing

import (
	"context"
	"errors"
	"testing"
	"time"

	"control-plane/internal/metering"
	"control-plane/internal/subscription"
)

type fakeMetering struct {
	entitlements map[string]float64
	usageValue   float64
	syncCalls    int
}

func (f *fakeMetering) CheckEntitlement(_ context.Context, _ string, featureKey string) (metering.EntitlementCheckResult, error) {
	return metering.EntitlementCheckResult{
		FeatureKey:  featureKey,
		Allowed:     true,
		Enforcement: metering.EnforcementHardBlock,
		Current:     f.usageValue,
		Limit:       30,
		Remaining:   30 - f.usageValue,
	}, nil
}

func (f *fakeMetering) QueryMeterUsage(_ context.Context, tenantID, meterSlug string, from, to time.Time) (metering.MeterUsageValue, error) {
	return metering.MeterUsageValue{
		MeterSlug:   meterSlug,
		Subject:     tenantID,
		Value:       f.usageValue,
		WindowStart: from,
		WindowEnd:   to,
	}, nil
}

func (f *fakeMetering) SyncEntitlement(_ context.Context, _ string, featureKey string, limit float64) error {
	f.syncCalls++
	if f.entitlements == nil {
		f.entitlements = make(map[string]float64)
	}
	f.entitlements[featureKey] = limit
	return nil
}

type fakeKillBill struct {
	failSub     bool
	pushedUsage []UsageRecord
}

func (f *fakeKillBill) CreateAccount(_ context.Context, tenantID, _, _ string) (string, error) {
	return "kb-acct-" + tenantID, nil
}

func (f *fakeKillBill) UpsertSubscription(_ context.Context, kbAccountID, _ string) (string, error) {
	if f.failSub {
		return "", ErrKillBillUpstream
	}
	return "kb-sub-" + kbAccountID, nil
}

func (f *fakeKillBill) PushUsage(_ context.Context, rec UsageRecord) error {
	f.pushedUsage = append(f.pushedUsage, rec)
	return nil
}

func (f *fakeKillBill) ListInvoices(_ context.Context, kbAccountID string) ([]KillBillInvoice, error) {
	return []KillBillInvoice{{InvoiceID: "inv-1", AccountID: kbAccountID, Amount: 19.0, Currency: "USD", Status: "COMMITTED"}}, nil
}

func (f *fakeKillBill) IssueRefund(_ context.Context, invoiceID string, in RefundInput) (RefundResult, error) {
	return RefundResult{RefundID: "ref-1", InvoiceID: invoiceID, Status: "PROCESSED", Amount: in.Amount, Currency: in.Currency}, nil
}

func TestSyncSubscription_KillBillThenOpenMeter(t *testing.T) {
	db, err := OpenGORMDB("file:test_sync_sub?mode=memory&cache=shared")
	if err != nil {
		t.Fatalf("OpenGORMDB: %v", err)
	}
	store := NewStore(db)
	fm := &fakeMetering{}
	fkb := &fakeKillBill{failSub: true}
	svc := NewService(store, fm, fkb, "secret")

	opCtx := subscription.WithScope(context.Background(), subscription.Scope{Role: subscription.RoleOperator})

	// If Kill Bill fails, OpenMeter must NOT be mutated.
	if _, err := svc.SyncSubscription(opCtx, "t-1", "iam", subscription.PlanPro); !errors.Is(err, ErrKillBillUpstream) {
		t.Fatalf("expected ErrKillBillUpstream, got %v", err)
	}
	if fm.syncCalls != 0 {
		t.Fatalf("expected 0 OpenMeter sync calls on Kill Bill failure, got %d", fm.syncCalls)
	}

	// Once Kill Bill succeeds, OpenMeter entitlement is updated (30 * 10 = 300 for pro).
	fkb.failSub = false
	res, err := svc.SyncSubscription(opCtx, "t-1", "iam", subscription.PlanPro)
	if err != nil {
		t.Fatalf("SyncSubscription: %v", err)
	}
	if res.KillBillAccountID != "kb-acct-t-1" || fm.entitlements["iam_users"] != 300 {
		t.Fatalf("unexpected sync result: %+v, entitlements=%+v", res, fm.entitlements)
	}
}

func TestRollup_IdempotentTrackingID(t *testing.T) {
	db, err := OpenGORMDB("file:test_rollup?mode=memory&cache=shared")
	if err != nil {
		t.Fatalf("OpenGORMDB: %v", err)
	}
	store := NewStore(db)
	fm := &fakeMetering{usageValue: 25}
	fkb := &fakeKillBill{}
	svc := NewService(store, fm, fkb, "secret")

	opCtx := subscription.WithScope(context.Background(), subscription.Scope{Role: subscription.RoleOperator})
	if err := store.UpsertAccount(opCtx, TenantBillingAccount{
		TenantID:          "t-rollup",
		KillBillAccountID: "kb-rollup",
		BillingStatus:     BillingStatusActive,
	}); err != nil {
		t.Fatalf("UpsertAccount: %v", err)
	}

	now := time.Date(2026, 12, 6, 12, 15, 0, 0, time.UTC)
	res1, err := svc.RunRollup(opCtx, now)
	if err != nil || res1.RecordsPushed != 4 || res1.SyncedTenants != 1 {
		t.Fatalf("RunRollup #1 = %+v, %v", res1, err)
	}

	// Running again in the same hour window must be a no-op because cursor advanced.
	res2, err := svc.RunRollup(opCtx, now)
	if err != nil || res2.RecordsPushed != 0 {
		t.Fatalf("RunRollup #2 expected 0 records, got %+v, %v", res2, err)
	}
}

func TestWebhook_DeduplicatesDeliveryID(t *testing.T) {
	db, err := OpenGORMDB("file:test_webhook?mode=memory&cache=shared")
	if err != nil {
		t.Fatalf("OpenGORMDB: %v", err)
	}
	store := NewStore(db)
	fm := &fakeMetering{}
	fkb := &fakeKillBill{}
	svc := NewService(store, fm, fkb, "wh-secret")

	opCtx := subscription.WithScope(context.Background(), subscription.Scope{Role: subscription.RoleOperator})
	if err := store.UpsertAccount(opCtx, TenantBillingAccount{
		TenantID:          "t-wh",
		KillBillAccountID: "kb-wh",
		BillingStatus:     BillingStatusActive,
	}); err != nil {
		t.Fatalf("UpsertAccount: %v", err)
	}

	// Invalid signature must fail.
	if err := svc.HandleWebhook(context.Background(), "wrong", KillBillWebhookPayload{
		DeliveryID: "del-1",
		EventType:  "OVERDUE_CHANGE",
		AccountID:  "kb-wh",
	}); !errors.Is(err, ErrInvalidWebhook) {
		t.Fatalf("expected ErrInvalidWebhook, got %v", err)
	}

	// Valid OVERDUE_CHANGE sets status to past_due.
	if err := svc.HandleWebhook(context.Background(), "wh-secret", KillBillWebhookPayload{
		DeliveryID: "del-1",
		EventType:  "OVERDUE_CHANGE",
		AccountID:  "kb-wh",
	}); err != nil {
		t.Fatalf("HandleWebhook: %v", err)
	}
	acct, err := store.GetAccount(opCtx, "t-wh")
	if err != nil || acct.BillingStatus != BillingStatusPastDue {
		t.Fatalf("expected past_due, got %+v, err=%v", acct, err)
	}

	// Duplicate delivery_id must be ignored even if EventType is PAYMENT_SUCCESS.
	if err := svc.HandleWebhook(context.Background(), "wh-secret", KillBillWebhookPayload{
		DeliveryID: "del-1",
		EventType:  "PAYMENT_SUCCESS",
		AccountID:  "kb-wh",
	}); err != nil {
		t.Fatalf("HandleWebhook duplicate: %v", err)
	}
	acct2, _ := store.GetAccount(opCtx, "t-wh")
	if acct2.BillingStatus != BillingStatusPastDue {
		t.Fatalf("duplicate delivery_id should not mutate status, got %s", acct2.BillingStatus)
	}
}
