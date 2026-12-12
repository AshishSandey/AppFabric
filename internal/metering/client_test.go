package metering

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestIngestCloudEvent_DeterministicID(t *testing.T) {
	var attempts atomic.Int32
	var capturedAuth string
	var capturedBody map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if (r.URL.Path != "/api/v1/events" && r.URL.Path != "/api/v1alpha1/events") || r.Method != http.MethodPost {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		capturedAuth = r.Header.Get("Authorization")
		if attempts.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&capturedBody); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	client, err := NewClient(Config{BaseURL: srv.URL, APIKey: "om-test-key"})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	err = client.IngestEvent(context.Background(), CloudEvent{
		ID:      "evt-iam-user-1",
		Source:  "appfabric/iam",
		Type:    "iam.user.active",
		Subject: "tenant-123",
		Time:    time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC),
		Data:    map[string]any{"value": 1},
	})
	if err != nil {
		t.Fatalf("IngestEvent failed: %v", err)
	}

	if attempts.Load() != 2 {
		t.Fatalf("expected 2 attempts (1 retry), got %d", attempts.Load())
	}
	if capturedAuth != "Bearer om-test-key" {
		t.Fatalf("auth = %q, want Bearer om-test-key", capturedAuth)
	}
	if capturedBody["id"] != "evt-iam-user-1" || capturedBody["subject"] != "tenant-123" || capturedBody["specversion"] != "1.0" {
		t.Fatalf("unexpected cloud event body: %#v", capturedBody)
	}
}

func TestCheckEntitlement_HardBlock(t *testing.T) {
	var failMode atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/subjects/tenant-123/entitlements/iam_users/value" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if failMode.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"hasAccess":false,"usage":30,"balance":0,"overage":0}`))
	}))
	defer srv.Close()

	client, err := NewClient(Config{BaseURL: srv.URL, APIKey: "om-test-key"})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	res, err := client.CheckEntitlement(context.Background(), "tenant-123", "iam_users")
	if err != nil {
		t.Fatalf("CheckEntitlement failed: %v", err)
	}
	if res.Allowed || res.Enforcement != EnforcementHardBlock || res.Current != 30 {
		t.Fatalf("unexpected entitlement result: %#v", res)
	}

	// Hard-block entitlements must fail closed when OpenMeter returns 500.
	failMode.Store(true)
	if _, err := client.CheckEntitlement(context.Background(), "tenant-123", "iam_users"); !errors.Is(err, ErrUpstream) {
		t.Fatalf("expected ErrUpstream on 500 for hard_block, got %v", err)
	}
}

func TestQueryMeterUsage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/meters/iam_users/values" && r.URL.Path != "/api/v1alpha1/meters/iam_users/values" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"value":12,"windowStart":"2026-12-01T00:00:00Z","windowEnd":"2026-12-06T00:00:00Z"}]}`))
	}))
	defer srv.Close()

	client, err := NewClient(Config{BaseURL: srv.URL, APIKey: "om-test-key"})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	val, err := client.QueryMeterUsage(context.Background(), "tenant-123", "iam_users", from, to)
	if err != nil {
		t.Fatalf("QueryMeterUsage: %v", err)
	}
	if val.Value != 12 || val.Subject != "tenant-123" || val.MeterSlug != "iam_users" {
		t.Fatalf("unexpected meter value: %#v", val)
	}
}

func TestKonnectV3_Paths(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v3/openmeter/events":
			w.WriteHeader(http.StatusNoContent)
		case "/v3/openmeter/subjects/t-1/entitlements/iam_users/value":
			_, _ = w.Write([]byte(`{"hasAccess":true,"usage":5,"balance":25,"overage":0}`))
		case "/v3/openmeter/meters/iam_users/values":
			_, _ = w.Write([]byte(`{"data":[{"value":5}]}`))
		default:
			t.Fatalf("unexpected v3 path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	client, err := NewClient(Config{BaseURL: srv.URL, APIKey: "kpat-test", APIVersion: "v3"})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if err := client.IngestEvent(context.Background(), CloudEvent{
		ID: "e-1", Source: "appfabric/iam", Type: "iam.user.active", Subject: "t-1",
	}); err != nil {
		t.Fatalf("IngestEvent v3: %v", err)
	}
	ent, err := client.CheckEntitlement(context.Background(), "t-1", "iam_users")
	if err != nil || !ent.Allowed || ent.Current != 5 {
		t.Fatalf("CheckEntitlement v3: %+v, %v", ent, err)
	}
	val, err := client.QueryMeterUsage(context.Background(), "t-1", "iam_users", time.Now().Add(-time.Hour), time.Now())
	if err != nil || val.Value != 5 {
		t.Fatalf("QueryMeterUsage v3: %+v, %v", val, err)
	}
	if len(paths) != 3 {
		t.Fatalf("expected 3 v3 requests, got %v", paths)
	}
}
