package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"control-plane/internal/tenant"
)

type TenantAPI struct {
	svc *tenant.Service
}

func NewTenantAPI(svc *tenant.Service) *TenantAPI {
	return &TenantAPI{svc: svc}
}

func (a *TenantAPI) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/public/realms", a.listPublicRealms)
	mux.HandleFunc("GET /api/v1/tenants", a.list)
	mux.HandleFunc("POST /api/v1/tenants", a.create)
	mux.HandleFunc("GET /api/v1/tenants/{id}", a.get)
}

func (a *TenantAPI) create(w http.ResponseWriter, r *http.Request) {
	var in tenant.CreateInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}

	t, err := a.svc.Create(r.Context(), in)
	if err != nil {
		switch {
		case errors.Is(err, tenant.ErrInvalid):
			writeError(w, http.StatusBadRequest, "invalid tenant")
		case errors.Is(err, tenant.ErrExists):
			writeError(w, http.StatusConflict, "tenant already exists")
		case errors.Is(err, tenant.ErrProvisionFailed):
			writeError(w, http.StatusBadGateway, "iam_provision_failed")
		default:
			writeError(w, http.StatusInternalServerError, "create failed")
		}
		return
	}

	w.Header().Set("Location", "/api/v1/tenants/"+t.ID)
	writeJSON(w, http.StatusCreated, t)
}

func (a *TenantAPI) get(w http.ResponseWriter, r *http.Request) {
	t, err := a.svc.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		if errors.Is(err, tenant.ErrNotFound) {
			writeError(w, http.StatusNotFound, "tenant not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "lookup failed")
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (a *TenantAPI) list(w http.ResponseWriter, r *http.Request) {
	clientID := r.URL.Query().Get("client_id")
	tenants, err := a.svc.ListByClient(r.Context(), clientID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "list failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenants": tenants})
}

type publicRealm struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}

func (a *TenantAPI) listPublicRealms(w http.ResponseWriter, r *http.Request) {
	tenants, err := a.svc.List(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "list failed")
		return
	}
	realms := make([]publicRealm, 0, len(tenants)+1)
	realms = append(realms, publicRealm{
		ID:   "master",
		Slug: "master",
		Name: "Platform Operator (master)",
	})
	for _, t := range tenants {
		realms = append(realms, publicRealm{
			ID:   t.ID,
			Slug: t.Slug,
			Name: t.Name,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"realms": realms})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}