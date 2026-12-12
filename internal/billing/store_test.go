package billing

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"control-plane/internal/subscription"
)

func TestStore_TenantIsolation_ErrForbidden(t *testing.T) {
	db, err := OpenGORMDB("file:test_isolation?mode=memory&cache=shared")
	if err != nil {
		t.Fatalf("OpenGORMDB: %v", err)
	}
	store := NewStore(db)

	opCtx := subscription.WithScope(context.Background(), subscription.Scope{Role: subscription.RoleOperator})
	if err := store.UpsertAccount(opCtx, TenantBillingAccount{
		TenantID:          "tenant-a",
		KillBillAccountID: "kb-acct-a",
		BillingStatus:     BillingStatusActive,
	}); err != nil {
		t.Fatalf("UpsertAccount: %v", err)
	}

	// Tenant B must receive ErrForbidden when reading Tenant A's billing account.
	tenantBCtx := subscription.WithScope(context.Background(), subscription.Scope{
		Role:     subscription.RoleTenant,
		TenantID: "tenant-b",
	})
	if _, err := store.GetAccount(tenantBCtx, "tenant-a"); !errors.Is(err, subscription.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for cross-tenant GetAccount, got %v", err)
	}

	// Tenant A can read its own billing account.
	tenantACtx := subscription.WithScope(context.Background(), subscription.Scope{
		Role:     subscription.RoleTenant,
		TenantID: "tenant-a",
	})
	acct, err := store.GetAccount(tenantACtx, "tenant-a")
	if err != nil || acct.KillBillAccountID != "kb-acct-a" {
		t.Fatalf("expected tenant-a account, got %+v, err=%v", acct, err)
	}
}

func TestKillBillClient_AccountAndRefund(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/1.0/kb/accounts":
			w.Header().Set("Location", "http://killbill/1.0/kb/accounts/kb-123")
			w.WriteHeader(http.StatusCreated)
		case r.Method == http.MethodPost && r.URL.Path == "/1.0/kb/payments/pay-1/refunds":
			w.Header().Set("Location", "http://killbill/1.0/kb/refunds/ref-999")
			w.WriteHeader(http.StatusCreated)
		default:
			t.Fatalf("unexpected Kill Bill request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()

	kb, err := NewKillBillClient(KillBillConfig{BaseURL: srv.URL, Username: "admin", Password: "password"})
	if err != nil {
		t.Fatalf("NewKillBillClient: %v", err)
	}
	acctID, err := kb.CreateAccount(context.Background(), "t-1", "Tenant One", "t1@example.com")
	if err != nil || acctID != "kb-123" {
		t.Fatalf("CreateAccount = %q, %v", acctID, err)
	}

	ref, err := kb.IssueRefund(context.Background(), "inv-1", RefundInput{
		PaymentID:  "pay-1",
		Amount:     19.00,
		Currency:   "USD",
		Reason:     "customer_requested",
		IsAdjusted: true,
	})
	if err != nil || ref.RefundID != "ref-999" || ref.Status != "PROCESSED" {
		t.Fatalf("IssueRefund = %+v, %v", ref, err)
	}
}
