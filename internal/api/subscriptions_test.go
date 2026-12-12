package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"control-plane/internal/subscription"
	"control-plane/internal/tenant"
)

type apiTenantChecker struct {
	svc *tenant.Service
}

func (c apiTenantChecker) Exists(ctx context.Context, id string) bool {
	_, err := c.svc.Get(ctx, id)
	return err == nil
}

func setupTestServer(t *testing.T) (*http.ServeMux, string, string) {
	t.Helper()
	mux := http.NewServeMux()
	var subs *subscription.Service
	tenants := tenant.NewService(
		tenant.NewMemoryStore(),
		tenant.WithOnCreated(func(ctx context.Context, tn tenant.Tenant) {
			if subs != nil {
				_ = subs.EnrollDefault(ctx, tn.ID)
			}
		}),
	)
	subs = subscription.NewService(subscription.NewMemoryStore(apiTenantChecker{svc: tenants}))

	NewTenantAPI(tenants).Routes(mux)
	NewSubscriptionAPI(subs).Routes(mux)
	NewDocsAPI().Routes(mux)

	t1, err := tenants.Create(context.Background(), tenant.CreateInput{Name: "Acme", Slug: "acme"})
	if err != nil {
		t.Fatalf("create t1: %v", err)
	}
	t2, err := tenants.Create(context.Background(), tenant.CreateInput{Name: "Beta", Slug: "beta"})
	if err != nil {
		t.Fatalf("create t2: %v", err)
	}
	return mux, t1.ID, t2.ID
}

func doReq(mux *http.ServeMux, method, path string, body any, role, tenantID string) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if role != "" {
		req.Header.Set("X-Actor-Role", role)
	}
	if tenantID != "" {
		req.Header.Set("X-Tenant-ID", tenantID)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestUsageSummaryEndpoint(t *testing.T) {
	mux, t1, _ := setupTestServer(t)

	// Record IAM gauge usage for t1 (auto-enrolled in iam/free).
	rec := doReq(mux, "POST", "/api/v1/tenants/"+t1+"/usage", map[string]any{
		"component":       "iam",
		"metric":          "users_count",
		"mode":            "gauge",
		"value":           15,
		"idempotency_key": "snap-1",
	}, "component", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("record usage: status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Tenant-level usage summary.
	uRec := doReq(mux, "GET", "/api/v1/tenants/"+t1+"/usage", nil, "tenant", t1)
	if uRec.Code != http.StatusOK {
		t.Fatalf("get tenant usage: status=%d body=%s", uRec.Code, uRec.Body.String())
	}
	var summary subscription.TenantUsageSummary
	if err := json.Unmarshal(uRec.Body.Bytes(), &summary); err != nil {
		t.Fatalf("unmarshal tenant usage: %v", err)
	}
	if len(summary.Components) != 1 || len(summary.Components[0].Metrics) != 2 {
		t.Fatalf("unexpected tenant usage summary: %+v", summary)
	}
	var usersMetric *subscription.MetricUsage
	for i := range summary.Components[0].Metrics {
		if summary.Components[0].Metrics[i].Metric == "users_count" {
			usersMetric = &summary.Components[0].Metrics[i]
		}
	}
	if usersMetric == nil || usersMetric.Current != 15 || usersMetric.Limit != 30 {
		t.Fatalf("unexpected users_count metric: %+v", usersMetric)
	}

	// Component-level usage summary (operator only).
	cForbidden := doReq(mux, "GET", "/api/v1/components/iam/usage", nil, "tenant", t1)
	if cForbidden.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for tenant on component usage, got %d", cForbidden.Code)
	}

	cRec := doReq(mux, "GET", "/api/v1/components/iam/usage", nil, "operator", "")
	if cRec.Code != http.StatusOK {
		t.Fatalf("get component usage: status=%d body=%s", cRec.Code, cRec.Body.String())
	}
	var compAgg subscription.ComponentAggregateUsage
	if err := json.Unmarshal(cRec.Body.Bytes(), &compAgg); err != nil {
		t.Fatalf("unmarshal component usage: %v", err)
	}
	if compAgg.Summary.TotalSubscriptions != 2 || len(compAgg.Tenants) != 2 {
		t.Fatalf("unexpected component aggregate: %+v", compAgg)
	}
}

func TestUsageCheckAndTenancyScope(t *testing.T) {
	mux, t1, t2 := setupTestServer(t)

	// Missing X-Actor-Role fails closed with 401.
	unauth := doReq(mux, "GET", "/api/v1/tenants/"+t1+"/subscriptions", nil, "", "")
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", unauth.Code)
	}

	// Cross-tenant access fails with 403.
	cross := doReq(mux, "GET", "/api/v1/tenants/"+t2+"/usage", nil, "tenant", t1)
	if cross.Code != http.StatusForbidden {
		t.Fatalf("expected 403 cross-tenant, got %d", cross.Code)
	}

	// Set gauge to 30 (at limit) and check +1 -> hard_block allowed=false.
	_ = doReq(mux, "POST", "/api/v1/tenants/"+t1+"/usage", map[string]any{
		"component":       "iam",
		"metric":          "users_count",
		"mode":            "gauge",
		"value":           30,
		"idempotency_key": "snap-30",
	}, "component", "")

	chk := doReq(mux, "POST", "/api/v1/tenants/"+t1+"/usage/check", map[string]any{
		"component":       "iam",
		"metric":          "users_count",
		"requested_delta": 1,
	}, "tenant", t1)
	if chk.Code != http.StatusOK {
		t.Fatalf("check usage: status=%d body=%s", chk.Code, chk.Body.String())
	}
	var chkRes subscription.UsageCheckResult
	_ = json.Unmarshal(chk.Body.Bytes(), &chkRes)
	if chkRes.Allowed || chkRes.Reason != "quota_exceeded" {
		t.Fatalf("expected hard_block quota_exceeded, got %+v", chkRes)
	}

	// Override to soft_warn -> allowed=true, warning=true.
	up := doReq(mux, "PUT", "/api/v1/tenants/"+t1+"/subscriptions/iam", map[string]any{
		"plan":   "free",
		"status": "active",
		"limit_overrides": map[string]any{
			"users_count": map[string]any{"limit": 30, "enforcement": "soft_warn"},
		},
	}, "operator", "")
	if up.Code != http.StatusOK {
		t.Fatalf("upsert override: status=%d body=%s", up.Code, up.Body.String())
	}

	chkWarn := doReq(mux, "POST", "/api/v1/tenants/"+t1+"/usage/check", map[string]any{
		"component":       "iam",
		"metric":          "users_count",
		"requested_delta": 1,
	}, "tenant", t1)
	var warnRes subscription.UsageCheckResult
	_ = json.Unmarshal(chkWarn.Body.Bytes(), &warnRes)
	if !warnRes.Allowed || !warnRes.Warning || warnRes.Reason != "soft_limit_exceeded" {
		t.Fatalf("expected soft_warn soft_limit_exceeded, got %+v", warnRes)
	}

	// Cancel subscription -> allowed=false, subscription_inactive.
	del := doReq(mux, "DELETE", "/api/v1/tenants/"+t1+"/subscriptions/iam", nil, "tenant", t1)
	if del.Code != http.StatusOK {
		t.Fatalf("cancel sub: status=%d", del.Code)
	}
	chkInactive := doReq(mux, "POST", "/api/v1/tenants/"+t1+"/usage/check", map[string]any{
		"component":       "iam",
		"metric":          "users_count",
		"requested_delta": 1,
	}, "tenant", t1)
	var inactiveRes subscription.UsageCheckResult
	_ = json.Unmarshal(chkInactive.Body.Bytes(), &inactiveRes)
	if inactiveRes.Allowed || inactiveRes.Reason != "subscription_inactive" {
		t.Fatalf("expected subscription_inactive, got %+v", inactiveRes)
	}
}

func TestSwaggerSpecHasSubscriptionEndpoints(t *testing.T) {
	mux, _, _ := setupTestServer(t)
	rec := doReq(mux, "GET", "/docs/openapi.json", nil, "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("openapi.json status=%d", rec.Code)
	}
	var spec struct {
		Paths map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &spec); err != nil {
		t.Fatalf("invalid openapi json: %v", err)
	}
	required := []string{
		"/api/v1/components",
		"/api/v1/components/{component}/usage",
		"/api/v1/limits/plans/{component}/{plan}",
		"/api/v1/tenants/{id}/subscriptions",
		"/api/v1/tenants/{id}/subscriptions/{component}",
		"/api/v1/tenants/{id}/usage",
		"/api/v1/tenants/{id}/usage/check",
	}
	for _, p := range required {
		if _, ok := spec.Paths[p]; !ok {
			t.Fatalf("missing path %s in openapi.json", p)
		}
	}
}
