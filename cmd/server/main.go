package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"time"

	"control-plane/internal/api"
	"control-plane/internal/billing"
	"control-plane/internal/iam"
	"control-plane/internal/metering"
	"control-plane/internal/subscription"
	"control-plane/internal/tenant"
)

type tenantChecker struct {
	svc *tenant.Service
}

func (c tenantChecker) Exists(ctx context.Context, id string) bool {
	_, err := c.svc.Get(ctx, id)
	return err == nil || !errors.Is(err, tenant.ErrNotFound)
}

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
		if err := iamClient.EnsureMasterConsoleClient(context.Background(), os.Getenv("CONSOLE_ORIGIN")); err != nil {
			log.Printf("ensure master console client: %v", err)
		}
		if err := iamClient.EnsureHomeRealm(context.Background(), os.Getenv("CONSOLE_ORIGIN")); err != nil {
			log.Printf("ensure home realm: %v", err)
		}
	}

	var subs *subscription.Service
	opts = append(opts, tenant.WithOnCreated(func(ctx context.Context, t tenant.Tenant) {
		if subs != nil {
			if err := subs.EnrollDefault(ctx, t.ID); err != nil {
				log.Printf("enroll default iam subscription for %s: %v", t.ID, err)
			}
		}
	}))

	tenants := tenant.NewService(tenant.NewMemoryStore(), opts...)
	subs = subscription.NewService(subscription.NewMemoryStore(tenantChecker{svc: tenants}))

	api.NewClientAPI(tenants).Routes(mux)
	api.NewTenantAPI(tenants).Routes(mux)
	subAPI := api.NewSubscriptionAPI(subs)

	if os.Getenv("METERING_BACKEND") == "openmeter" {
		omURL := os.Getenv("OPENMETER_URL")
		if omURL == "" {
			omURL = "https://openmeter.cloud"
		}
		omClient, err := metering.NewClient(metering.Config{
			BaseURL: omURL,
			APIKey:  os.Getenv("OPENMETER_API_KEY"),
		})
		if err != nil {
			log.Fatalf("init openmeter client: %v", err)
		}
		kbURL := os.Getenv("KILLBILL_URL")
		if kbURL == "" {
			kbURL = "http://localhost:8082"
		}
		kbClient, err := billing.NewKillBillClient(billing.KillBillConfig{
			BaseURL:   kbURL,
			Username:  os.Getenv("KILLBILL_USERNAME"),
			Password:  os.Getenv("KILLBILL_PASSWORD"),
			APIKey:    os.Getenv("KILLBILL_API_KEY"),
			APISecret: os.Getenv("KILLBILL_API_SECRET"),
		})
		if err != nil {
			log.Fatalf("init killbill client: %v", err)
		}
		gormDB, err := billing.OpenGORMDB(os.Getenv("BILLING_DB_DSN"))
		if err != nil {
			log.Fatalf("init billing gorm db: %v", err)
		}
		billingSvc := billing.NewService(billing.NewStore(gormDB), omClient, kbClient, os.Getenv("KILLBILL_WEBHOOK_SECRET"))
		subAPI.RoutesCatalogOnly(mux)
		api.NewBillingAPI(billingSvc).Routes(mux)
		log.Printf("openmeter + killbill billing backend enabled (url=%s)", omURL)
	} else {
		subAPI.Routes(mux)
	}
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