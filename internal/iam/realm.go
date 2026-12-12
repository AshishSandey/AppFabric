package iam

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
)

const (
	HomeRealm      = "appfabric"
	BrokerClientID = "appfabric-broker"
)

var (
	ErrAlreadyExists = errors.New("realm already exists")
	ErrNotFound      = errors.New("entity not found")
)

type ProvisionRealmRequest struct {
	RealmID       string `json:"realm_id"`
	DisplayName   string `json:"display_name"`
	AdminEmail    string `json:"admin_email"`
	AdminPassword string `json:"admin_password"`
}

type ProvisionRealmResponse struct {
	RealmID     string `json:"realm_id"`
	IssuerURL   string `json:"issuer_url"`
	AdminUserID string `json:"admin_user_id"`
}

type keycloakClientRep struct {
	ID       string `json:"id"`
	ClientID string `json:"clientId"`
}

type keycloakRoleRep struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type keycloakUserRep struct {
	ID       string `json:"id"`
	Username string `json:"username"`
}

func (c *Client) ProvisionRealm(ctx context.Context, req ProvisionRealmRequest) (*ProvisionRealmResponse, error) {
	if req.RealmID == "" {
		return nil, fmt.Errorf("realm_id is required")
	}

	token, err := c.GetMasterToken(ctx)
	if err != nil {
		return nil, fmt.Errorf("get master token: %w", err)
	}

	// 1. Create Realm
	realmPayload := map[string]any{
		"id":          req.RealmID,
		"realm":       req.RealmID,
		"displayName": req.DisplayName,
		"enabled":     true,
	}
	realmBody, err := json.Marshal(realmPayload)
	if err != nil {
		return nil, fmt.Errorf("marshal realm payload: %w", err)
	}

	createRealmURL := fmt.Sprintf("%s/admin/realms", c.cfg.BaseURL)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, createRealmURL, bytes.NewReader(realmBody))
	if err != nil {
		return nil, fmt.Errorf("create realm request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+token)
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("execute create realm: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusConflict {
		return nil, ErrAlreadyExists
	}
	if resp.StatusCode != http.StatusCreated {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("create realm failed (status %d): %s", resp.StatusCode, string(b))
	}

	issuerURL := fmt.Sprintf("%s/realms/%s", c.publicBaseURL(), req.RealmID)
	out := &ProvisionRealmResponse{
		RealmID:   req.RealmID,
		IssuerURL: issuerURL,
	}

	compensate := func(stepErr error) (*ProvisionRealmResponse, error) {
		_ = c.DeleteRealm(ctx, req.RealmID)
		return nil, stepErr
	}

	consoleOrigin := strings.TrimSpace(os.Getenv("CONSOLE_ORIGIN"))
	if consoleOrigin == "" {
		consoleOrigin = "http://localhost:5173"
	}
	if err := c.configureAdminConsoleClient(ctx, token, req.RealmID, consoleOrigin); err != nil {
		return compensate(fmt.Errorf("configure admin console client: %w", err))
	}

	if err := c.configureHomeIdP(ctx, token, req.RealmID, consoleOrigin); err != nil {
		return compensate(fmt.Errorf("configure home idp: %w", err))
	}

	// 2. If admin email and password provided, seed admin user
	if req.AdminEmail != "" && req.AdminPassword != "" {
		userPayload := map[string]any{
			"username":        "admin",
			"email":           req.AdminEmail,
			"firstName":       "Admin",
			"lastName":        "User",
			"enabled":         true,
			"emailVerified":   true,
			"requiredActions": []string{},
			"credentials": []map[string]any{
				{
					"type":      "password",
					"value":     req.AdminPassword,
					"temporary": false,
				},
			},
		}
		userBody, err := json.Marshal(userPayload)
		if err != nil {
			return compensate(fmt.Errorf("marshal user payload: %w", err))
		}

		createUserURL := fmt.Sprintf("%s/admin/realms/%s/users", c.cfg.BaseURL, req.RealmID)
		uReq, err := http.NewRequestWithContext(ctx, http.MethodPost, createUserURL, bytes.NewReader(userBody))
		if err != nil {
			return compensate(fmt.Errorf("create user request: %w", err))
		}
		uReq.Header.Set("Authorization", "Bearer "+token)
		uReq.Header.Set("Content-Type", "application/json")

		uResp, err := c.httpClient.Do(uReq)
		if err != nil {
			return compensate(fmt.Errorf("execute create user: %w", err))
		}
		defer uResp.Body.Close()

		if uResp.StatusCode != http.StatusCreated {
			b, _ := io.ReadAll(uResp.Body)
			return compensate(fmt.Errorf("create user failed (status %d): %s", uResp.StatusCode, string(b)))
		}

		// Extract User ID from Location header or lookup
		var userID string
		loc := uResp.Header.Get("Location")
		if loc != "" {
			parts := strings.Split(loc, "/")
			userID = parts[len(parts)-1]
		}
		if userID == "" {
			userID, err = c.lookupUserID(ctx, token, req.RealmID, "admin")
			if err != nil {
				return compensate(fmt.Errorf("lookup user id: %w", err))
			}
		}
		out.AdminUserID = userID

		// Assign realm-admin role
		if err := c.assignRealmAdminRole(ctx, token, req.RealmID, userID); err != nil {
			return compensate(fmt.Errorf("assign realm-admin role: %w", err))
		}
	}

	return out, nil
}

func (c *Client) configureAdminConsoleClient(ctx context.Context, token, realm, consoleOrigin string) error {
	clientsURL := fmt.Sprintf("%s/admin/realms/%s/clients?clientId=security-admin-console", c.cfg.BaseURL, realm)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, clientsURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("lookup security-admin-console status %d: %s", resp.StatusCode, string(b))
	}

	var clients []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&clients); err != nil {
		return err
	}
	if len(clients) == 0 {
		return nil
	}
	clientObj := clients[0]
	clientUUID, _ := clientObj["id"].(string)
	if clientUUID == "" {
		return nil
	}

	clientObj["standardFlowEnabled"] = true
	clientObj["publicClient"] = true
	attrs, _ := clientObj["attributes"].(map[string]any)
	if attrs == nil {
		attrs = make(map[string]any)
	}
	attrs["pkce.code.challenge.method"] = "S256"
	clientObj["attributes"] = attrs
	consoleOrigin = strings.TrimRight(consoleOrigin, "/")
	clientObj["webOrigins"] = mergeStringSlice(clientObj["webOrigins"], []string{consoleOrigin, "+"})
	clientObj["redirectUris"] = mergeStringSlice(clientObj["redirectUris"], []string{consoleOrigin + "/*", "/admin/" + realm + "/console/*"})

	raw, err := json.Marshal(clientObj)
	if err != nil {
		return err
	}
	updateURL := fmt.Sprintf("%s/admin/realms/%s/clients/%s", c.cfg.BaseURL, realm, clientUUID)
	uReq, err := http.NewRequestWithContext(ctx, http.MethodPut, updateURL, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	uReq.Header.Set("Authorization", "Bearer "+token)
	uReq.Header.Set("Content-Type", "application/json")

	uResp, err := c.httpClient.Do(uReq)
	if err != nil {
		return err
	}
	defer uResp.Body.Close()
	if uResp.StatusCode < 200 || uResp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(uResp.Body, 4096))
		return fmt.Errorf("update security-admin-console status %d: %s", uResp.StatusCode, string(b))
	}
	return nil
}

func mergeStringSlice(existing any, additions []string) []string {
	seen := make(map[string]struct{})
	var out []string
	add := func(s string) {
		if s == "" {
			return
		}
		if _, ok := seen[s]; ok {
			return
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	if list, ok := existing.([]any); ok {
		for _, item := range list {
			if s, ok := item.(string); ok {
				add(s)
			}
		}
	} else if list, ok := existing.([]string); ok {
		for _, s := range list {
			add(s)
		}
	}
	for _, s := range additions {
		add(s)
	}
	return out
}

// EnsureMasterConsoleClient configures security-admin-console in master realm for PKCE S256 and Console CORS.
func (c *Client) EnsureMasterConsoleClient(ctx context.Context, consoleOrigin string) error {
	if strings.TrimSpace(consoleOrigin) == "" {
		consoleOrigin = "http://localhost:5173"
	}
	token, err := c.GetMasterToken(ctx)
	if err != nil {
		return err
	}
	return c.configureAdminConsoleClient(ctx, token, "master", consoleOrigin)
}

// EnsureHomeRealm idempotently creates and configures the local "appfabric" Home realm
// with security-admin-console (PKCE S256 + webOrigins) and the appfabric-broker confidential client.
func (c *Client) EnsureHomeRealm(ctx context.Context, consoleOrigin string) error {
	if strings.TrimSpace(consoleOrigin) == "" {
		consoleOrigin = strings.TrimSpace(os.Getenv("CONSOLE_ORIGIN"))
	}
	if consoleOrigin == "" {
		consoleOrigin = "http://localhost:5173"
	}
	token, err := c.GetMasterToken(ctx)
	if err != nil {
		return fmt.Errorf("get master token: %w", err)
	}
	return c.ensureHomeRealmWithToken(ctx, token, consoleOrigin)
}

func (c *Client) ensureHomeRealmWithToken(ctx context.Context, token, consoleOrigin string) error {
	realmPayload, err := json.Marshal(map[string]any{
		"id":          HomeRealm,
		"realm":       HomeRealm,
		"displayName": "AppFabric Console",
		"enabled":     true,
	})
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("%s/admin/realms", c.cfg.BaseURL), bytes.NewReader(realmPayload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusConflict {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("ensure home realm failed (status %d): %s", resp.StatusCode, string(b))
	}

	if err := c.configureAdminConsoleClient(ctx, token, HomeRealm, consoleOrigin); err != nil {
		return fmt.Errorf("configure home console client: %w", err)
	}
	if _, err := c.ensureBrokerClient(ctx, token); err != nil {
		return fmt.Errorf("ensure broker client: %w", err)
	}
	return nil
}

func (c *Client) ensureBrokerClient(ctx context.Context, token string) (string, error) {
	lookupURL := fmt.Sprintf("%s/admin/realms/%s/clients?clientId=%s", c.cfg.BaseURL, HomeRealm, BrokerClientID)
	getClients := func() ([]keycloakClientRep, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, lookupURL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := c.httpClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusNotFound {
			return nil, ErrNotFound
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
			return nil, fmt.Errorf("lookup broker client status %d: %s", resp.StatusCode, string(b))
		}
		var clients []keycloakClientRep
		if err := json.NewDecoder(resp.Body).Decode(&clients); err != nil {
			return nil, err
		}
		return clients, nil
	}

	clients, err := getClients()
	if err != nil {
		return "", err
	}
	if len(clients) == 0 {
		payload, err := json.Marshal(map[string]any{
			"clientId":                  BrokerClientID,
			"enabled":                   true,
			"publicClient":              false,
			"standardFlowEnabled":       true,
			"directAccessGrantsEnabled": false,
			"serviceAccountsEnabled":    false,
			"redirectUris":              []string{"*"},
			"webOrigins":                []string{"+"},
		})
		if err != nil {
			return "", err
		}
		createURL := fmt.Sprintf("%s/admin/realms/%s/clients", c.cfg.BaseURL, HomeRealm)
		cReq, err := http.NewRequestWithContext(ctx, http.MethodPost, createURL, bytes.NewReader(payload))
		if err != nil {
			return "", err
		}
		cReq.Header.Set("Authorization", "Bearer "+token)
		cReq.Header.Set("Content-Type", "application/json")
		cResp, err := c.httpClient.Do(cReq)
		if err != nil {
			return "", err
		}
		defer cResp.Body.Close()
		if cResp.StatusCode != http.StatusCreated && cResp.StatusCode != http.StatusConflict {
			b, _ := io.ReadAll(io.LimitReader(cResp.Body, 4096))
			return "", fmt.Errorf("create broker client status %d: %s", cResp.StatusCode, string(b))
		}
		clients, err = getClients()
		if err != nil {
			return "", err
		}
		if len(clients) == 0 {
			return "", fmt.Errorf("broker client %s not found after creation", BrokerClientID)
		}
	}

	secretURL := fmt.Sprintf("%s/admin/realms/%s/clients/%s/client-secret", c.cfg.BaseURL, HomeRealm, clients[0].ID)
	sReq, err := http.NewRequestWithContext(ctx, http.MethodGet, secretURL, nil)
	if err != nil {
		return "", err
	}
	sReq.Header.Set("Authorization", "Bearer "+token)
	sResp, err := c.httpClient.Do(sReq)
	if err != nil {
		return "", err
	}
	defer sResp.Body.Close()
	if sResp.StatusCode < 200 || sResp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(sResp.Body, 4096))
		return "", fmt.Errorf("get broker client secret status %d: %s", sResp.StatusCode, string(b))
	}
	var secretRep struct {
		Value string `json:"value"`
	}
	if err := json.NewDecoder(sResp.Body).Decode(&secretRep); err != nil {
		return "", err
	}
	return secretRep.Value, nil
}

func (c *Client) publicBaseURL() string {
	if pub := strings.TrimRight(strings.TrimSpace(os.Getenv("KEYCLOAK_PUBLIC_URL")), "/"); pub != "" {
		return pub
	}
	if strings.Contains(c.cfg.BaseURL, "://keycloak:") {
		return strings.Replace(c.cfg.BaseURL, "://keycloak:", "://localhost:", 1)
	}
	return c.cfg.BaseURL
}

func (c *Client) configureHomeIdP(ctx context.Context, token, tenantRealm, consoleOrigin string) error {
	brokerSecret, err := c.ensureBrokerClient(ctx, token)
	if errors.Is(err, ErrNotFound) {
		if err := c.ensureHomeRealmWithToken(ctx, token, consoleOrigin); err != nil {
			return err
		}
		brokerSecret, err = c.ensureBrokerClient(ctx, token)
	}
	if err != nil {
		return err
	}

	internalIssuer := fmt.Sprintf("%s/realms/%s", c.cfg.BaseURL, HomeRealm)
	publicIssuer := fmt.Sprintf("%s/realms/%s", c.publicBaseURL(), HomeRealm)
	idpPayload := map[string]any{
		"alias":                     HomeRealm,
		"displayName":               "AppFabric Home",
		"providerId":                "oidc",
		"enabled":                   true,
		"trustEmail":                true,
		"storeToken":                false,
		"addReadTokenRoleOnCreate":  false,
		"firstBrokerLoginFlowAlias": "first broker login",
		"config": map[string]any{
			"clientId":          BrokerClientID,
			"clientSecret":      brokerSecret,
			"authorizationUrl":  publicIssuer + "/protocol/openid-connect/auth",
			"tokenUrl":          internalIssuer + "/protocol/openid-connect/token",
			"userInfoUrl":       internalIssuer + "/protocol/openid-connect/userinfo",
			"jwksUrl":           internalIssuer + "/protocol/openid-connect/certs",
			"logoutUrl":         publicIssuer + "/protocol/openid-connect/logout",
			"issuer":            publicIssuer,
			"defaultScope":      "openid profile email",
			"syncMode":          "FORCE",
			"useJwksUrl":        "true",
			"validateSignature": "true",
			"disableUserInfo":   "true",
		},
	}
	raw, err := json.Marshal(idpPayload)
	if err != nil {
		return err
	}

	idpURL := fmt.Sprintf("%s/admin/realms/%s/identity-provider/instances", c.cfg.BaseURL, tenantRealm)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, idpURL, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusConflict {
		putURL := fmt.Sprintf("%s/admin/realms/%s/identity-provider/instances/%s", c.cfg.BaseURL, tenantRealm, HomeRealm)
		pReq, err := http.NewRequestWithContext(ctx, http.MethodPut, putURL, bytes.NewReader(raw))
		if err != nil {
			return err
		}
		pReq.Header.Set("Authorization", "Bearer "+token)
		pReq.Header.Set("Content-Type", "application/json")
		pResp, err := c.httpClient.Do(pReq)
		if err != nil {
			return err
		}
		defer pResp.Body.Close()
		if pResp.StatusCode < 200 || pResp.StatusCode >= 300 {
			b, _ := io.ReadAll(io.LimitReader(pResp.Body, 4096))
			return fmt.Errorf("update home idp status %d: %s", pResp.StatusCode, string(b))
		}
	} else if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("create home idp status %d: %s", resp.StatusCode, string(b))
	}

	if err := c.configureFirstBrokerLoginFlow(ctx, token, tenantRealm); err != nil {
		return err
	}

	// TODO(authz): replace hardcoded realm-admin IdP mapper when Authorization milestone lands
	mapperPayload, err := json.Marshal(map[string]any{
		"name":                   "appfabric-realm-admin",
		"identityProviderAlias":  HomeRealm,
		"identityProviderMapper": "oidc-hardcoded-role-idp-mapper",
		"config": map[string]any{
			"syncMode": "INHERIT",
			"role":     "realm-management.realm-admin",
		},
	})
	if err != nil {
		return err
	}
	mapperURL := fmt.Sprintf("%s/admin/realms/%s/identity-provider/instances/%s/mappers", c.cfg.BaseURL, tenantRealm, HomeRealm)
	mReq, err := http.NewRequestWithContext(ctx, http.MethodPost, mapperURL, bytes.NewReader(mapperPayload))
	if err != nil {
		return err
	}
	mReq.Header.Set("Authorization", "Bearer "+token)
	mReq.Header.Set("Content-Type", "application/json")
	mResp, err := c.httpClient.Do(mReq)
	if err != nil {
		return err
	}
	defer mResp.Body.Close()
	if mResp.StatusCode != http.StatusCreated && mResp.StatusCode != http.StatusConflict && mResp.StatusCode != http.StatusNoContent {
		b, _ := io.ReadAll(io.LimitReader(mResp.Body, 4096))
		return fmt.Errorf("create home idp mapper status %d: %s", mResp.StatusCode, string(b))
	}
	return nil
}

func (c *Client) configureFirstBrokerLoginFlow(ctx context.Context, token, tenantRealm string) error {
	execURL := fmt.Sprintf("%s/admin/realms/%s/authentication/flows/first%%20broker%%20login/executions", c.cfg.BaseURL, tenantRealm)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, execURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("get first-broker-login executions status %d: %s", resp.StatusCode, string(b))
	}

	var execs []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&execs); err != nil {
		return err
	}
	for _, ex := range execs {
		pid, _ := ex["providerId"].(string)
		if pid == "idp-review-profile" && ex["requirement"] != "DISABLED" {
			ex["requirement"] = "DISABLED"
			raw, err := json.Marshal(ex)
			if err != nil {
				return err
			}
			uReq, err := http.NewRequestWithContext(ctx, http.MethodPut, execURL, bytes.NewReader(raw))
			if err != nil {
				return err
			}
			uReq.Header.Set("Authorization", "Bearer "+token)
			uReq.Header.Set("Content-Type", "application/json")
			uResp, err := c.httpClient.Do(uReq)
			if err != nil {
				return err
			}
			uResp.Body.Close()
			if uResp.StatusCode < 200 || uResp.StatusCode >= 300 {
				return fmt.Errorf("disable review-profile execution status %d", uResp.StatusCode)
			}
		}
	}
	return nil
}

type TenantProvisioner struct {
	client *Client
}

func NewTenantProvisioner(client *Client) *TenantProvisioner {
	return &TenantProvisioner{client: client}
}

func (p *TenantProvisioner) ProvisionRealm(ctx context.Context, slug, name string) (string, string, error) {
	resp, err := p.client.ProvisionRealm(ctx, ProvisionRealmRequest{
		RealmID:       slug,
		DisplayName:   name,
		AdminEmail:    fmt.Sprintf("admin@%s.local", slug),
		AdminPassword: "InitialAdminPassword123!",
	})
	if err != nil {
		return "", "", err
	}
	return resp.RealmID, resp.IssuerURL, nil
}

func (c *Client) lookupUserID(ctx context.Context, token, realm, username string) (string, error) {
	lookupURL := fmt.Sprintf("%s/admin/realms/%s/users?username=%s&exact=true", c.cfg.BaseURL, realm, username)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, lookupURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var users []keycloakUserRep
	if err := json.NewDecoder(resp.Body).Decode(&users); err != nil {
		return "", err
	}
	if len(users) == 0 {
		return "", fmt.Errorf("user %s not found in realm %s", username, realm)
	}
	return users[0].ID, nil
}

func (c *Client) assignRealmAdminRole(ctx context.Context, token, realm, userID string) error {
	// Find realm-management client UUID
	clientsURL := fmt.Sprintf("%s/admin/realms/%s/clients?clientId=realm-management", c.cfg.BaseURL, realm)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, clientsURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var clients []keycloakClientRep
	if err := json.NewDecoder(resp.Body).Decode(&clients); err != nil {
		return err
	}
	if len(clients) == 0 {
		return fmt.Errorf("realm-management client not found in realm %s", realm)
	}
	clientUUID := clients[0].ID

	// Find realm-admin role
	roleURL := fmt.Sprintf("%s/admin/realms/%s/clients/%s/roles/realm-admin", c.cfg.BaseURL, realm, clientUUID)
	rReq, err := http.NewRequestWithContext(ctx, http.MethodGet, roleURL, nil)
	if err != nil {
		return err
	}
	rReq.Header.Set("Authorization", "Bearer "+token)

	rResp, err := c.httpClient.Do(rReq)
	if err != nil {
		return err
	}
	defer rResp.Body.Close()

	var role keycloakRoleRep
	if err := json.NewDecoder(rResp.Body).Decode(&role); err != nil {
		return err
	}

	// Map role to user
	mapURL := fmt.Sprintf("%s/admin/realms/%s/users/%s/role-mappings/clients/%s", c.cfg.BaseURL, realm, userID, clientUUID)
	rolePayload, err := json.Marshal([]keycloakRoleRep{role})
	if err != nil {
		return err
	}

	mReq, err := http.NewRequestWithContext(ctx, http.MethodPost, mapURL, bytes.NewReader(rolePayload))
	if err != nil {
		return err
	}
	mReq.Header.Set("Authorization", "Bearer "+token)
	mReq.Header.Set("Content-Type", "application/json")

	mResp, err := c.httpClient.Do(mReq)
	if err != nil {
		return err
	}
	defer mResp.Body.Close()

	if mResp.StatusCode != http.StatusNoContent && mResp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(mResp.Body)
		return fmt.Errorf("role mapping failed (status %d): %s", mResp.StatusCode, string(b))
	}

	return nil
}
