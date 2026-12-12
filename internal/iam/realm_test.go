package iam_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"control-plane/internal/iam"
)

func TestProvisionRealmAndSeedAdmin(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	client, err := iam.NewClient(iam.Config{
		BaseURL:       "http://localhost:8081",
		AdminUsername: "admin",
		AdminPassword: "admin",
	})
	if err != nil {
		t.Fatalf("unexpected NewClient error: %v", err)
	}

	realmSlug := fmt.Sprintf("tenant-test-%d", time.Now().UnixNano())
	req := iam.ProvisionRealmRequest{
		RealmID:       realmSlug,
		DisplayName:   "Test Acme Tenant",
		AdminEmail:    "admin@acme.test",
		AdminPassword: "SecretAdminPassword123!",
	}

	// 1. Provision realm and seed admin
	resp, err := client.ProvisionRealm(ctx, req)
	if err != nil {
		t.Fatalf("expected ProvisionRealm to succeed: %v", err)
	}

	if resp.RealmID != realmSlug {
		t.Errorf("expected RealmID %s, got %s", realmSlug, resp.RealmID)
	}
	if resp.AdminUserID == "" {
		t.Errorf("expected non-empty AdminUserID")
	}

	expectedIssuer := fmt.Sprintf("http://localhost:8081/realms/%s", realmSlug)
	if resp.IssuerURL != expectedIssuer {
		t.Errorf("expected IssuerURL %s, got %s", expectedIssuer, resp.IssuerURL)
	}

	// 2. Duplicate realm creation returns ErrAlreadyExists
	_, err = client.ProvisionRealm(ctx, req)
	if !errors.Is(err, iam.ErrAlreadyExists) {
		t.Fatalf("expected ErrAlreadyExists on duplicate realm creation, got: %v", err)
	}

	// 3. Test that the seeded admin user can authenticate via Keycloak's native OIDC token endpoint
	tokenEndpoint := fmt.Sprintf("http://localhost:8081/realms/%s/protocol/openid-connect/token", realmSlug)
	form := url.Values{
		"client_id":  {"admin-cli"},
		"grant_type": {"password"},
		"username":   {"admin"},
		"password":   {"SecretAdminPassword123!"},
	}

	tokenReq, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatalf("failed to create token request: %v", err)
	}
	tokenReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	httpCli := &http.Client{Timeout: 5 * time.Second}
	tokenResp, err := httpCli.Do(tokenReq)
	if err != nil {
		t.Fatalf("failed to execute token request: %v", err)
	}
	defer tokenResp.Body.Close()

	if tokenResp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(tokenResp.Body)
		t.Fatalf("expected status 200 from tenant token endpoint, got %d: %s", tokenResp.StatusCode, string(b))
	}

	// 4. Verify JWKS certs endpoint is accessible for offline token verification
	certsEndpoint := fmt.Sprintf("http://localhost:8081/realms/%s/protocol/openid-connect/certs", realmSlug)
	certsResp, err := httpCli.Get(certsEndpoint)
	if err != nil {
		t.Fatalf("failed to get JWKS certs: %v", err)
	}
	defer certsResp.Body.Close()

	if certsResp.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200 from JWKS certs endpoint, got %d", certsResp.StatusCode)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type fakeKeycloak struct {
	mu            sync.Mutex
	realms        map[string]bool
	clients       map[string]map[string]map[string]any // realm -> clientId -> clientObj
	idps          map[string]map[string]map[string]any // realm -> alias -> idpObj
	mappers       map[string]map[string][]map[string]any
	executions    map[string][]map[string]any
	deletedRealms []string
	failNextIdP   bool
}

func newFakeKeycloak() *fakeKeycloak {
	return &fakeKeycloak{
		realms:     map[string]bool{"master": true},
		clients:    make(map[string]map[string]map[string]any),
		idps:       make(map[string]map[string]map[string]any),
		mappers:    make(map[string]map[string][]map[string]any),
		executions: make(map[string][]map[string]any),
	}
}

func jsonResp(status int, v any) *http.Response {
	var body []byte
	if v != nil {
		body, _ = json.Marshal(v)
	}
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(bytes.NewReader(body)),
	}
}

func (fk *fakeKeycloak) initRealm(realm string) {
	if fk.clients[realm] == nil {
		fk.clients[realm] = map[string]map[string]any{
			"security-admin-console": {
				"id":       realm + "-sac-uuid",
				"clientId": "security-admin-console",
			},
		}
	}
	if fk.executions[realm] == nil {
		fk.executions[realm] = []map[string]any{
			{"id": "exec-review-profile", "providerId": "idp-review-profile", "requirement": "REQUIRED"},
			{"id": "exec-create-unique", "providerId": "idp-create-user-if-unique", "requirement": "ALTERNATIVE"},
		}
	}
}

func (fk *fakeKeycloak) roundTrip(r *http.Request) (*http.Response, error) {
	fk.mu.Lock()
	defer fk.mu.Unlock()

	p := r.URL.Path
	if p == "/realms/master/protocol/openid-connect/token" && r.Method == http.MethodPost {
		return jsonResp(http.StatusOK, map[string]any{"access_token": "tok-master", "expires_in": 300}), nil
	}

	if p == "/admin/realms" && r.Method == http.MethodPost {
		var payload map[string]any
		_ = json.NewDecoder(r.Body).Decode(&payload)
		realm, _ := payload["realm"].(string)
		if fk.realms[realm] {
			return jsonResp(http.StatusConflict, map[string]string{"errorMessage": "Conflict"}), nil
		}
		fk.realms[realm] = true
		fk.initRealm(realm)
		return jsonResp(http.StatusCreated, nil), nil
	}

	parts := strings.Split(strings.TrimPrefix(p, "/admin/realms/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		return jsonResp(http.StatusNotFound, nil), nil
	}
	realm := parts[0]
	if !fk.realms[realm] {
		return jsonResp(http.StatusNotFound, nil), nil
	}
	fk.initRealm(realm)

	if len(parts) == 1 && r.Method == http.MethodDelete {
		delete(fk.realms, realm)
		delete(fk.clients, realm)
		delete(fk.idps, realm)
		delete(fk.mappers, realm)
		delete(fk.executions, realm)
		fk.deletedRealms = append(fk.deletedRealms, realm)
		return jsonResp(http.StatusNoContent, nil), nil
	}

	// Clients endpoints
	if len(parts) >= 2 && parts[1] == "clients" {
		if len(parts) == 2 && r.Method == http.MethodGet {
			cid := r.URL.Query().Get("clientId")
			if c, ok := fk.clients[realm][cid]; ok {
				return jsonResp(http.StatusOK, []map[string]any{c}), nil
			}
			return jsonResp(http.StatusOK, []map[string]any{}), nil
		}
		if len(parts) == 2 && r.Method == http.MethodPost {
			var c map[string]any
			_ = json.NewDecoder(r.Body).Decode(&c)
			cid, _ := c["clientId"].(string)
			if _, exists := fk.clients[realm][cid]; exists {
				return jsonResp(http.StatusConflict, nil), nil
			}
			c["id"] = realm + "-" + cid + "-uuid"
			fk.clients[realm][cid] = c
			return jsonResp(http.StatusCreated, nil), nil
		}
		if len(parts) == 3 && r.Method == http.MethodPut {
			uuid := parts[2]
			var updated map[string]any
			_ = json.NewDecoder(r.Body).Decode(&updated)
			for k, v := range fk.clients[realm] {
				if v["id"] == uuid {
					fk.clients[realm][k] = updated
					return jsonResp(http.StatusNoContent, nil), nil
				}
			}
			return jsonResp(http.StatusNotFound, nil), nil
		}
		if len(parts) == 4 && parts[3] == "client-secret" && r.Method == http.MethodGet {
			return jsonResp(http.StatusOK, map[string]string{"type": "secret", "value": "broker-secret-xyz"}), nil
		}
	}

	// Identity provider endpoints
	if len(parts) >= 3 && parts[1] == "identity-provider" && parts[2] == "instances" {
		if fk.failNextIdP {
			fk.failNextIdP = false
			return jsonResp(http.StatusInternalServerError, map[string]string{"error": "injected failure"}), nil
		}
		if len(parts) == 3 && r.Method == http.MethodPost {
			var idp map[string]any
			_ = json.NewDecoder(r.Body).Decode(&idp)
			alias, _ := idp["alias"].(string)
			if fk.idps[realm] == nil {
				fk.idps[realm] = make(map[string]map[string]any)
			}
			if _, exists := fk.idps[realm][alias]; exists {
				return jsonResp(http.StatusConflict, nil), nil
			}
			fk.idps[realm][alias] = idp
			return jsonResp(http.StatusCreated, nil), nil
		}
		if len(parts) == 4 && r.Method == http.MethodPut {
			alias := parts[3]
			var idp map[string]any
			_ = json.NewDecoder(r.Body).Decode(&idp)
			if fk.idps[realm] == nil {
				fk.idps[realm] = make(map[string]map[string]any)
			}
			fk.idps[realm][alias] = idp
			return jsonResp(http.StatusNoContent, nil), nil
		}
		if len(parts) == 5 && parts[4] == "mappers" && r.Method == http.MethodPost {
			alias := parts[3]
			var m map[string]any
			_ = json.NewDecoder(r.Body).Decode(&m)
			if fk.mappers[realm] == nil {
				fk.mappers[realm] = make(map[string][]map[string]any)
			}
			fk.mappers[realm][alias] = append(fk.mappers[realm][alias], m)
			return jsonResp(http.StatusCreated, nil), nil
		}
	}

	// First-broker-login executions
	if len(parts) == 5 && parts[1] == "authentication" && parts[2] == "flows" && parts[4] == "executions" {
		if r.Method == http.MethodGet {
			return jsonResp(http.StatusOK, fk.executions[realm]), nil
		}
		if r.Method == http.MethodPut {
			var ex map[string]any
			_ = json.NewDecoder(r.Body).Decode(&ex)
			for i, existing := range fk.executions[realm] {
				if existing["id"] == ex["id"] {
					fk.executions[realm][i]["requirement"] = ex["requirement"]
				}
			}
			return jsonResp(http.StatusNoContent, nil), nil
		}
	}

	return jsonResp(http.StatusNotFound, nil), nil
}

func TestEnsureHomeRealmAndIdPBrokering(t *testing.T) {
	ctx := context.Background()
	fk := newFakeKeycloak()
	client, err := iam.NewClient(iam.Config{
		BaseURL:       "http://localhost:8081",
		AdminUsername: "admin",
		AdminPassword: "admin",
		HTTPClient:    &http.Client{Transport: roundTripFunc(fk.roundTrip)},
	})
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}

	// 1. EnsureHomeRealm succeeds and is idempotent on 409 Conflict
	if err := client.EnsureHomeRealm(ctx, "http://localhost:5173"); err != nil {
		t.Fatalf("first EnsureHomeRealm failed: %v", err)
	}
	if err := client.EnsureHomeRealm(ctx, "http://localhost:5173"); err != nil {
		t.Fatalf("second EnsureHomeRealm (409 idempotency) failed: %v", err)
	}

	// Verify security-admin-console PKCE S256 + webOrigins and appfabric-broker exist in appfabric
	sac := fk.clients["appfabric"]["security-admin-console"]
	attrs, _ := sac["attributes"].(map[string]any)
	if attrs["pkce.code.challenge.method"] != "S256" {
		t.Fatalf("expected PKCE S256 on security-admin-console, got %+v", attrs)
	}
	if origins, _ := sac["webOrigins"].([]any); len(origins) == 0 {
		t.Fatalf("expected webOrigins on security-admin-console, got %+v", sac["webOrigins"])
	}
	broker := fk.clients["appfabric"]["appfabric-broker"]
	if broker == nil || broker["publicClient"] != false {
		t.Fatalf("expected confidential appfabric-broker client, got %+v", broker)
	}

	// 2. Partial failure during ProvisionRealm triggers DeleteRealm compensation so retry does not wedge
	fk.failNextIdP = true
	_, err = client.ProvisionRealm(ctx, iam.ProvisionRealmRequest{
		RealmID:     "acme-prod",
		DisplayName: "Acme Prod",
	})
	if err == nil {
		t.Fatalf("expected ProvisionRealm to fail on injected IdP error")
	}
	if len(fk.deletedRealms) != 1 || fk.deletedRealms[0] != "acme-prod" {
		t.Fatalf("expected DeleteRealm compensation for acme-prod, got %v", fk.deletedRealms)
	}

	// Retry succeeds cleanly
	resp, err := client.ProvisionRealm(ctx, iam.ProvisionRealmRequest{
		RealmID:     "acme-prod",
		DisplayName: "Acme Prod",
	})
	if err != nil {
		t.Fatalf("retry ProvisionRealm failed: %v", err)
	}
	if resp.RealmID != "acme-prod" {
		t.Fatalf("unexpected RealmID: %s", resp.RealmID)
	}

	// Verify OIDC IdP, first-broker-login review-profile disabled, and hardcoded role mapper
	idp := fk.idps["acme-prod"]["appfabric"]
	if idp == nil || idp["providerId"] != "oidc" {
		t.Fatalf("expected appfabric OIDC IdP on acme-prod, got %+v", idp)
	}
	cfg, _ := idp["config"].(map[string]any)
	if cfg["clientId"] != "appfabric-broker" || cfg["clientSecret"] != "broker-secret-xyz" {
		t.Fatalf("unexpected IdP config: %+v", cfg)
	}
	if fk.executions["acme-prod"][0]["requirement"] != "DISABLED" {
		t.Fatalf("expected idp-review-profile execution DISABLED, got %+v", fk.executions["acme-prod"][0])
	}
	mappers := fk.mappers["acme-prod"]["appfabric"]
	if len(mappers) != 1 || mappers[0]["identityProviderMapper"] != "oidc-hardcoded-role-idp-mapper" {
		t.Fatalf("expected oidc-hardcoded-role-idp-mapper, got %+v", mappers)
	}
	mCfg, _ := mappers[0]["config"].(map[string]any)
	if mCfg["role"] != "realm-management.realm-admin" {
		t.Fatalf("expected role realm-management.realm-admin, got %+v", mCfg)
	}
}
