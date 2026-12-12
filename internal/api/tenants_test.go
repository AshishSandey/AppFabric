package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"control-plane/internal/iam"
	"control-plane/internal/tenant"
)

func newTestMux() *http.ServeMux {
	mux := http.NewServeMux()
	svc := tenant.NewService(tenant.NewMemoryStore())
	NewTenantAPI(svc).Routes(mux)
	return mux
}

func do(mux *http.ServeMux, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestCreateTenant(t *testing.T) {
	mux := newTestMux()

	rec := do(mux, http.MethodPost, "/api/v1/tenants", `{"name":"Acme","slug":"acme"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("code = %d, want %d: %s", rec.Code, http.StatusCreated, rec.Body)
	}
	if loc := rec.Header().Get("Location"); !strings.HasPrefix(loc, "/api/v1/tenants/") {
		t.Fatalf("location = %q", loc)
	}

	var got tenant.Tenant
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Slug != "acme" {
		t.Fatalf("slug = %q", got.Slug)
	}
}

func TestCreateDuplicate(t *testing.T) {
	mux := newTestMux()
	body := `{"name":"Acme","slug":"acme"}`

	do(mux, http.MethodPost, "/api/v1/tenants", body)
	rec := do(mux, http.MethodPost, "/api/v1/tenants", body)
	if rec.Code != http.StatusConflict {
		t.Fatalf("code = %d, want %d", rec.Code, http.StatusConflict)
	}
}

func TestCreateInvalid(t *testing.T) {
	rec := do(newTestMux(), http.MethodPost, "/api/v1/tenants", `{"name":"","slug":"x"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("code = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestGetMissing(t *testing.T) {
	rec := do(newTestMux(), http.MethodGet, "/api/v1/tenants/missing", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("code = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

func TestListEmpty(t *testing.T) {
	rec := do(newTestMux(), http.MethodGet, "/api/v1/tenants", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"tenants":[]`) {
		t.Fatalf("body = %s", rec.Body)
	}
}

func TestCreateTenantWithKeycloakProvisioner(t *testing.T) {
	iamClient, err := iam.NewClient(iam.Config{
		BaseURL:       "http://localhost:8081",
		AdminUsername: "admin",
		AdminPassword: "admin",
	})
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}

	slug := fmt.Sprintf("test-api-%d", time.Now().UnixNano())
	t.Cleanup(func() {
		_ = iamClient.DeleteRealm(context.Background(), slug)
	})
	prov := iam.NewTenantProvisioner(iamClient)
	svc := tenant.NewService(tenant.NewMemoryStore(), tenant.WithProvisioner(prov))

	mux := http.NewServeMux()
	NewTenantAPI(svc).Routes(mux)

	body := `{"name":"Keycloak Test Tenant","slug":"` + slug + `"}`
	rec := do(mux, http.MethodPost, "/api/v1/tenants", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("code = %d, want %d: %s", rec.Code, http.StatusCreated, rec.Body)
	}

	var created tenant.Tenant
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if created.RealmID != slug {
		t.Errorf("expected RealmID %s, got %s", slug, created.RealmID)
	}
	expectedIssuer := "http://localhost:8081/realms/" + slug
	if created.IssuerURL != expectedIssuer {
		t.Errorf("expected IssuerURL %s, got %s", expectedIssuer, created.IssuerURL)
	}
	if created.Status != tenant.StatusReady {
		t.Errorf("expected StatusReady, got %s", created.Status)
	}
}

func TestPublicRealms(t *testing.T) {
	svc := tenant.NewService(tenant.NewMemoryStore())
	mux := http.NewServeMux()
	NewTenantAPI(svc).Routes(mux)

	rec := do(mux, http.MethodPost, "/api/v1/tenants", `{"name":"Acme","slug":"acme-realms"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create code = %d", rec.Code)
	}

	listRec := do(mux, http.MethodGet, "/api/v1/public/realms", "")
	if listRec.Code != http.StatusOK {
		t.Fatalf("public realms code = %d, want 200", listRec.Code)
	}

	var out struct {
		Realms []struct {
			ID   string `json:"id"`
			Slug string `json:"slug"`
			Name string `json:"name"`
		} `json:"realms"`
	}
	if err := json.NewDecoder(listRec.Body).Decode(&out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(out.Realms) != 2 || out.Realms[0].Slug != "master" || out.Realms[1].Slug != "acme-realms" {
		t.Fatalf("unexpected realms: %+v", out.Realms)
	}
}

func TestClientAPIAndTenantFiltering(t *testing.T) {
	svc := tenant.NewService(tenant.NewMemoryStore())
	mux := http.NewServeMux()
	NewClientAPI(svc).Routes(mux)
	NewTenantAPI(svc).Routes(mux)

	// 1. Create two clients
	c1Rec := do(mux, http.MethodPost, "/api/v1/clients", `{"slug":"acme","name":"Acme Corp"}`)
	if c1Rec.Code != http.StatusCreated {
		t.Fatalf("create client 1 code = %d, want 201: %s", c1Rec.Code, c1Rec.Body)
	}
	var c1 tenant.Client
	if err := json.NewDecoder(c1Rec.Body).Decode(&c1); err != nil {
		t.Fatalf("decode c1: %v", err)
	}

	c2Rec := do(mux, http.MethodPost, "/api/v1/clients", `{"slug":"beta","name":"Beta Inc"}`)
	if c2Rec.Code != http.StatusCreated {
		t.Fatalf("create client 2 code = %d, want 201: %s", c2Rec.Code, c2Rec.Body)
	}
	var c2 tenant.Client
	if err := json.NewDecoder(c2Rec.Body).Decode(&c2); err != nil {
		t.Fatalf("decode c2: %v", err)
	}

	// Duplicate client slug -> 409
	dupRec := do(mux, http.MethodPost, "/api/v1/clients", `{"slug":"acme","name":"Acme Dup"}`)
	if dupRec.Code != http.StatusConflict {
		t.Fatalf("dup client code = %d, want 409", dupRec.Code)
	}

	// List clients
	listClientsRec := do(mux, http.MethodGet, "/api/v1/clients", "")
	if listClientsRec.Code != http.StatusOK {
		t.Fatalf("list clients code = %d, want 200", listClientsRec.Code)
	}
	var clientsOut struct {
		Clients []tenant.Client `json:"clients"`
	}
	if err := json.NewDecoder(listClientsRec.Body).Decode(&clientsOut); err != nil {
		t.Fatalf("decode clients: %v", err)
	}
	if len(clientsOut.Clients) != 2 {
		t.Fatalf("len(clients) = %d, want 2", len(clientsOut.Clients))
	}

	// 2. Create tenants for c1 and c2, plus unknown client_id rejection
	t1Rec := do(mux, http.MethodPost, "/api/v1/tenants", fmt.Sprintf(`{"client_id":%q,"slug":"acme-prod","name":"Acme Prod","isolation_mode":"dedicated"}`, c1.ID))
	if t1Rec.Code != http.StatusCreated {
		t.Fatalf("create t1 code = %d, want 201: %s", t1Rec.Code, t1Rec.Body)
	}
	t2Rec := do(mux, http.MethodPost, "/api/v1/tenants", fmt.Sprintf(`{"client_id":%q,"slug":"beta-dev","name":"Beta Dev"}`, c2.ID))
	if t2Rec.Code != http.StatusCreated {
		t.Fatalf("create t2 code = %d, want 201: %s", t2Rec.Code, t2Rec.Body)
	}
	badRec := do(mux, http.MethodPost, "/api/v1/tenants", `{"client_id":"cli_unknown","slug":"bad-ten","name":"Bad Ten"}`)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("bad client_id code = %d, want 400: %s", badRec.Code, badRec.Body)
	}

	// 3. Filter GET /api/v1/tenants?client_id=...
	filteredRec := do(mux, http.MethodGet, "/api/v1/tenants?client_id="+c1.ID, "")
	if filteredRec.Code != http.StatusOK {
		t.Fatalf("filtered tenants code = %d, want 200", filteredRec.Code)
	}
	var filteredOut struct {
		Tenants []tenant.Tenant `json:"tenants"`
	}
	if err := json.NewDecoder(filteredRec.Body).Decode(&filteredOut); err != nil {
		t.Fatalf("decode filtered tenants: %v", err)
	}
	if len(filteredOut.Tenants) != 1 || filteredOut.Tenants[0].Slug != "acme-prod" || filteredOut.Tenants[0].IsolationMode != tenant.IsolationDedicated {
		t.Fatalf("unexpected filtered tenants: %+v", filteredOut.Tenants)
	}
}

type failingProvisioner struct{}

func (failingProvisioner) ProvisionRealm(context.Context, string, string) (string, string, error) {
	return "", "", fmt.Errorf("keycloak unreachable")
}

func TestCreateTenantProvisionFailed(t *testing.T) {
	svc := tenant.NewService(tenant.NewMemoryStore(), tenant.WithProvisioner(failingProvisioner{}))
	mux := http.NewServeMux()
	NewTenantAPI(svc).Routes(mux)

	rec := do(mux, http.MethodPost, "/api/v1/tenants", `{"name":"Fail Tenant","slug":"fail-tenant"}`)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("code = %d, want %d: %s", rec.Code, http.StatusBadGateway, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), `"iam_provision_failed"`) {
		t.Fatalf("body = %s, want iam_provision_failed", rec.Body)
	}
}