package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDocsEndpoints(t *testing.T) {
	mux := http.NewServeMux()
	NewDocsAPI().Routes(mux)

	// 1. Test Swagger UI HTML endpoint
	req := httptest.NewRequest(http.MethodGet, "/docs", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200 from /docs, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "SwaggerUIBundle") {
		t.Fatalf("expected SwaggerUIBundle in response HTML")
	}

	// 2. Test OpenAPI Spec JSON endpoint
	reqJSON := httptest.NewRequest(http.MethodGet, "/docs/openapi.json", nil)
	recJSON := httptest.NewRecorder()
	mux.ServeHTTP(recJSON, reqJSON)

	if recJSON.Code != http.StatusOK {
		t.Fatalf("expected status 200 from /docs/openapi.json, got %d", recJSON.Code)
	}

	var parsed map[string]any
	if err := json.Unmarshal(recJSON.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("expected valid JSON from /docs/openapi.json: %v", err)
	}

	if parsed["openapi"] != "3.0.3" {
		t.Fatalf("expected openapi version 3.0.3, got %v", parsed["openapi"])
	}
}
