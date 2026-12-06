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