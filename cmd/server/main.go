package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"

	"control-plane/internal/api"
	"control-plane/internal/iam"
	"control-plane/internal/tenant"
)

type statusResponse struct {
	Service   string    `json:"service"`
	Version   string    `json:"version"`
	Status    string    `json:"status"`
	StartedAt time.Time `json:"started_at"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("encode response: %v", err)
	}
}

func healthz() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}
}

func status() http.HandlerFunc {
	started := time.Now()
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, statusResponse{
			Service:   "control-plane-api",
			Version:   os.Getenv("VERSION"),
			Status:    "ok",
			StartedAt: started,
		})
	}
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthz())
	mux.HandleFunc("GET /api/v1/status", status())

	keycloakURL := os.Getenv("KEYCLOAK_URL")
	if keycloakURL == "" {
		keycloakURL = "http://localhost:8081"
	}

	var opts []tenant.Option
	iamClient, err := iam.NewClient(iam.Config{
		BaseURL:       keycloakURL,
		AdminUsername: "admin",
		AdminPassword: "admin",
	})
	if err == nil {
		opts = append(opts, tenant.WithProvisioner(iam.NewTenantProvisioner(iamClient)))
		log.Printf("keycloak provisioner enabled at %s", keycloakURL)
	}

	tenants := tenant.NewService(tenant.NewMemoryStore(), opts...)
	api.NewTenantAPI(tenants).Routes(mux)
	api.NewDocsAPI().Routes(mux)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("control-plane api listening on :%s", port)
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		log.Fatal(err)
	}
}