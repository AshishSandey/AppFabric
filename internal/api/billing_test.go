package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"control-plane/internal/billing"
	"control-plane/internal/metering"
	"control-plane/internal/subscription"
)

func setupTestBillingAPI(t *testing.T) (*http.ServeMux, *billing.Store) {
	t.Helper()
	db, err := billing.OpenGORMDB("file:" + t.Name() + "?mode=memory&cache=shared")
	if err != nil {
		t.Fatalf("OpenGORMDB: %v", err)
	}
	store := billing.NewStore(db)

	omSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`{"hasAccess":true,"usage":12,"balance":18,"overage":0}`))
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	t.Cleanup(omSrv.Close)

	kbSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/1.0/kb/accounts":
			w.Header().Set("Location", "http://kb/1.0/kb/accounts/kb-acct-1")
			w.WriteHeader(http.StatusCreated)
		case r.Method == http.MethodPost && r.URL.Path == "/1.0/kb/subscriptions":
			w.Header().Set("Location", "http://kb/1.0/kb/subscriptions/kb-sub-1")
			w.WriteHeader(http.StatusCreated)
		case r.Method == http.MethodPost && r.URL.Path == "/1.0/kb/payments/pay-1/refunds":
			w.Header().Set("Location", "http://kb/1.0/kb/refunds/kb-ref-1")
			w.WriteHeader(http.StatusCreated)
		default:
			_, _ = w.Write([]byte(`[]`))
		}
	}))
	t.Cleanup(kbSrv.Close)

	omClient, err := metering.NewClient(metering.Config{BaseURL: omSrv.URL, APIKey: "om-key"})
	if err != nil {
		t.Fatalf("metering.NewClient: %v", err)
	}
	kbClient, err := billing.NewKillBillClient(billing.KillBillConfig{BaseURL: kbSrv.URL})
	if err != nil {
		t.Fatalf("billing.NewKillBillClient: %v", err)
	}

	svc := billing.NewService(store, omClient, kbClient, "wh-secret")
	mux := http.NewServeMux()
	NewBillingAPI(svc).Routes(mux)
	return mux, store
}

func TestAPI_UsageBFF_TenantScoped(t *testing.T) {
	mux, store := setupTestBillingAPI(t)
	opCtx := subscription.WithScope(context.Background(), subscription.Scope{Role: subscription.RoleOperator})
	_ = store.UpsertAccount(opCtx, billing.TenantBillingAccount{
		TenantID:          "t-1",
		KillBillAccountID: "kb-acct-1",
	})

	// Cross-tenant must fail with 403.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/tenants/t-1/usage", nil)
	req.Header.Set("X-Actor-Role", "tenant")
	req.Header.Set("X-Tenant-ID", "t-other")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-tenant status = %d, want 403", rec.Code)
	}

	// Matching tenant succeeds with 200.
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/tenants/t-1/usage", nil)
	req2.Header.Set("X-Actor-Role", "tenant")
	req2.Header.Set("X-Tenant-ID", "t-1")
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("tenant usage status = %d, want 200: %s", rec2.Code, rec2.Body.String())
	}
}

func TestAPI_Refund_OperatorOnly(t *testing.T) {
	mux, store := setupTestBillingAPI(t)
	opCtx := subscription.WithScope(context.Background(), subscription.Scope{Role: subscription.RoleOperator})
	_ = store.UpsertAccount(opCtx, billing.TenantBillingAccount{
		TenantID:          "t-1",
		KillBillAccountID: "kb-acct-1",
	})

	payload, _ := json.Marshal(billing.RefundInput{PaymentID: "pay-1", Amount: 19, Currency: "USD"})

	// Tenant role must be rejected with 403.
	req := httptest.NewRequest(http.MethodPost, "/api/v1/tenants/t-1/invoices/inv-1/refund", bytes.NewReader(payload))
	req.Header.Set("X-Actor-Role", "tenant")
	req.Header.Set("X-Tenant-ID", "t-1")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("tenant refund status = %d, want 403", rec.Code)
	}

	// Operator succeeds with 200.
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/tenants/t-1/invoices/inv-1/refund", bytes.NewReader(payload))
	req2.Header.Set("X-Actor-Role", "operator")
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("operator refund status = %d, want 200: %s", rec2.Code, rec2.Body.String())
	}
}

func TestAPI_KillBillWebhook_Auth(t *testing.T) {
	mux, _ := setupTestBillingAPI(t)

	body := []byte(`{"delivery_id":"d-1","eventType":"PAYMENT_SUCCESS","accountId":"kb-acct-1"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/billing/webhooks/killbill", bytes.NewReader(body))
	req.Header.Set("X-Killbill-Signature", "bad")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("bad webhook signature = %d, want 401", rec.Code)
	}

	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/billing/webhooks/killbill", bytes.NewReader(body))
	req2.Header.Set("X-Killbill-Signature", "wh-secret")
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("valid webhook = %d, want 200: %s", rec2.Code, rec2.Body.String())
	}
}
