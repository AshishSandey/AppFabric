package api

import (
	_ "embed"
	"net/http"
)

type DocsAPI struct{}

func NewDocsAPI() *DocsAPI {
	return &DocsAPI{}
}

func (d *DocsAPI) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /docs/openapi.json", d.openAPISpec)
	mux.HandleFunc("GET /docs", d.swaggerUI)
	mux.HandleFunc("GET /swagger", d.swaggerUI)
}

func (d *DocsAPI) openAPISpec(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(openAPISpecJSON))
}

func (d *DocsAPI) swaggerUI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(swaggerHTML))
}

const swaggerHTML = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <title>AppFabric Control Plane — API Docs</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5.18.2/swagger-ui.css" />
  <link rel="icon" type="image/png" href="https://unpkg.com/swagger-ui-dist@5.18.2/favicon-32x32.png" />
  <style>
    html { box-sizing: border-box; overflow: -moz-scrollbars-vertical; overflow-y: scroll; }
    *, *:before, *:after { box-sizing: inherit; }
    body { margin: 0; background: #fafafa; }
    .topbar { display: none !important; }
  </style>
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5.18.2/swagger-ui-bundle.js"></script>
  <script src="https://unpkg.com/swagger-ui-dist@5.18.2/swagger-ui-standalone-preset.js"></script>
  <script>
  window.onload = function() {
    window.ui = SwaggerUIBundle({
      url: "/docs/openapi.json",
      dom_id: '#swagger-ui',
      deepLinking: true,
      presets: [
        SwaggerUIBundle.presets.apis,
        SwaggerUIStandalonePreset
      ],
      plugins: [
        SwaggerUIBundle.plugins.DownloadUrl
      ],
      layout: "StandaloneLayout"
    });
  };
  </script>
</body>
</html>`

const openAPISpecJSON = `{
  "openapi": "3.0.3",
  "info": {
    "title": "AppFabric Control Plane API",
    "description": "Multi-tenant developer platform control plane. Manages tenant lifecycles, automated Keycloak realm provisioning, and cluster primitives.",
    "version": "0.1.0",
    "contact": {
      "name": "AppFabric Engineering",
      "url": "https://github.com/AshishSandey/AppFabric"
    }
  },
  "servers": [
    {
      "url": "http://localhost:8080",
      "description": "Local Development Server"
    }
  ],
  "tags": [
    {
      "name": "Tenants",
      "description": "Tenant lifecycle and realm provisioning"
    },
    {
      "name": "Components",
      "description": "Component catalog and plan default limits"
    },
    {
      "name": "Subscriptions",
      "description": "Per-tenant component subscriptions and overrides"
    },
    {
      "name": "Usage",
      "description": "Usage tracking, pre-flight quota checks, and component-level aggregation"
    },
    {
      "name": "System",
      "description": "Health and service observability"
    }
  ],
  "paths": {
    "/healthz": {
      "get": {
        "tags": ["System"],
        "summary": "Health Probe",
        "description": "Kubernetes / docker liveness and readiness probe.",
        "responses": {
          "200": {
            "description": "Server is healthy and responsive."
          }
        }
      }
    },
    "/api/v1/status": {
      "get": {
        "tags": ["System"],
        "summary": "Service Status",
        "description": "Returns runtime metadata, service version, and uptime.",
        "responses": {
          "200": {
            "description": "Service status details",
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/StatusResponse"
                }
              }
            }
          }
        }
      }
    },
    "/api/v1/tenants": {
      "get": {
        "tags": ["Tenants"],
        "summary": "List Tenants",
        "description": "Returns a list of all provisioned tenants in the platform.",
        "responses": {
          "200": {
            "description": "Array of tenants",
            "content": {
              "application/json": {
                "schema": {
                  "type": "object",
                  "properties": {
                    "tenants": {
                      "type": "array",
                      "items": {
                        "$ref": "#/components/schemas/Tenant"
                      }
                    }
                  }
                }
              }
            }
          }
        }
      },
      "post": {
        "tags": ["Tenants"],
        "summary": "Create Tenant",
        "description": "Creates a new tenant and automatically provisions an isolated Keycloak IAM realm with dedicated keys, scopes, and seeded admin user.",
        "requestBody": {
          "required": true,
          "content": {
            "application/json": {
              "schema": {
                "$ref": "#/components/schemas/CreateTenantInput"
              }
            }
          }
        },
        "responses": {
          "201": {
            "description": "Tenant created and Keycloak realm provisioned successfully.",
            "headers": {
              "Location": {
                "schema": { "type": "string" },
                "description": "URI of the newly created tenant."
              }
            },
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/Tenant"
                }
              }
            }
          },
          "400": {
            "description": "Invalid input or malformed JSON payload."
          },
          "409": {
            "description": "Tenant with this slug already exists."
          },
          "500": {
            "description": "Internal server error or Keycloak provisioning failure."
          }
        }
      }
    },
    "/api/v1/tenants/{id}": {
      "get": {
        "tags": ["Tenants"],
        "summary": "Get Tenant by ID",
        "description": "Looks up a tenant by internal ID.",
        "parameters": [
          {
            "name": "id",
            "in": "path",
            "required": true,
            "description": "Tenant ID (32-character hex string)",
            "schema": { "type": "string" }
          }
        ],
        "responses": {
          "200": {
            "description": "Tenant details",
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/Tenant"
                }
              }
            }
          },
          "404": {
            "description": "Tenant not found."
          }
        }
      }
    },
    "/api/v1/components": {
      "get": {
        "tags": ["Components"],
        "summary": "List Components & Plan Limits",
        "description": "Returns the component catalog (iam, database, storage, events) with plan default limits.",
        "responses": {
          "200": { "description": "Component catalog" },
          "401": { "description": "Unauthorized" }
        }
      }
    },
    "/api/v1/components/{component}/usage": {
      "get": {
        "tags": ["Usage"],
        "summary": "Get Component-Level Usage",
        "description": "Operator-only aggregate usage and per-tenant breakdown for a component.",
        "parameters": [
          { "name": "component", "in": "path", "required": true, "schema": { "type": "string" } },
          { "name": "period", "in": "query", "required": false, "schema": { "type": "string" } }
        ],
        "responses": {
          "200": { "description": "Component aggregate usage" },
          "401": { "description": "Unauthorized" },
          "403": { "description": "Forbidden (operator only)" },
          "404": { "description": "Component not found" }
        }
      }
    },
    "/api/v1/limits/plans/{component}/{plan}": {
      "put": {
        "tags": ["Components"],
        "summary": "Update Plan Default Limits",
        "parameters": [
          { "name": "component", "in": "path", "required": true, "schema": { "type": "string" } },
          { "name": "plan", "in": "path", "required": true, "schema": { "type": "string" } }
        ],
        "responses": {
          "200": { "description": "Updated plan limits" },
          "400": { "description": "Invalid input" },
          "401": { "description": "Unauthorized" },
          "403": { "description": "Forbidden (operator only)" },
          "404": { "description": "Component or plan not found" }
        }
      }
    },
    "/api/v1/tenants/{id}/subscriptions": {
      "get": {
        "tags": ["Subscriptions"],
        "summary": "List Tenant Component Subscriptions",
        "parameters": [
          { "name": "id", "in": "path", "required": true, "schema": { "type": "string" } }
        ],
        "responses": {
          "200": { "description": "Tenant subscriptions" },
          "401": { "description": "Unauthorized" },
          "403": { "description": "Forbidden" },
          "404": { "description": "Tenant not found" }
        }
      }
    },
    "/api/v1/tenants/{id}/subscriptions/{component}": {
      "put": {
        "tags": ["Subscriptions"],
        "summary": "Subscribe or Update Component Subscription",
        "parameters": [
          { "name": "id", "in": "path", "required": true, "schema": { "type": "string" } },
          { "name": "component", "in": "path", "required": true, "schema": { "type": "string" } }
        ],
        "responses": {
          "200": { "description": "Subscription updated" },
          "201": { "description": "Subscription created" },
          "400": { "description": "Invalid input" },
          "401": { "description": "Unauthorized" },
          "403": { "description": "Forbidden" },
          "404": { "description": "Tenant or component not found" }
        }
      },
      "delete": {
        "tags": ["Subscriptions"],
        "summary": "Cancel Component Subscription",
        "parameters": [
          { "name": "id", "in": "path", "required": true, "schema": { "type": "string" } },
          { "name": "component", "in": "path", "required": true, "schema": { "type": "string" } }
        ],
        "responses": {
          "200": { "description": "Subscription cancelled" },
          "401": { "description": "Unauthorized" },
          "403": { "description": "Forbidden" },
          "404": { "description": "Tenant or subscription not found" }
        }
      }
    },
    "/api/v1/tenants/{id}/usage": {
      "get": {
        "tags": ["Usage"],
        "summary": "Get Tenant Usage Summary",
        "parameters": [
          { "name": "id", "in": "path", "required": true, "schema": { "type": "string" } },
          { "name": "component", "in": "query", "required": false, "schema": { "type": "string" } },
          { "name": "period", "in": "query", "required": false, "schema": { "type": "string" } }
        ],
        "responses": {
          "200": { "description": "Tenant usage summary" },
          "401": { "description": "Unauthorized" },
          "403": { "description": "Forbidden" },
          "404": { "description": "Tenant not found" }
        }
      },
      "post": {
        "tags": ["Usage"],
        "summary": "Record Usage Event or Snapshot",
        "parameters": [
          { "name": "id", "in": "path", "required": true, "schema": { "type": "string" } }
        ],
        "responses": {
          "200": { "description": "Usage recorded" },
          "400": { "description": "Invalid input" },
          "401": { "description": "Unauthorized" },
          "403": { "description": "Forbidden" },
          "404": { "description": "Tenant or subscription not found" },
          "409": { "description": "Idempotency conflict" }
        }
      }
    },
    "/api/v1/tenants/{id}/usage/check": {
      "post": {
        "tags": ["Usage"],
        "summary": "Pre-Flight Entitlement & Quota Check",
        "parameters": [
          { "name": "id", "in": "path", "required": true, "schema": { "type": "string" } }
        ],
        "responses": {
          "200": { "description": "Quota check decision" },
          "400": { "description": "Invalid input" },
          "401": { "description": "Unauthorized" },
          "403": { "description": "Forbidden" },
          "404": { "description": "Tenant or subscription not found" }
        }
      }
    }
  },
  "components": {
    "schemas": {
      "Tenant": {
        "type": "object",
        "properties": {
          "id": { "type": "string", "example": "9a8b7c6d5e4f3a2b1c0d9e8f7a6b5c4d" },
          "slug": { "type": "string", "example": "acme-corp" },
          "name": { "type": "string", "example": "Acme Corporation" },
          "plan": { "type": "string", "example": "free" },
          "status": { "type": "string", "example": "ready" },
          "realm_id": { "type": "string", "example": "acme-corp", "description": "Keycloak realm identifier" },
          "issuer_url": { "type": "string", "example": "http://localhost:8081/realms/acme-corp", "description": "OIDC Token Issuer URL" },
          "created_at": { "type": "string", "format": "date-time" }
        }
      },
      "CreateTenantInput": {
        "type": "object",
        "required": ["name", "slug"],
        "properties": {
          "name": { "type": "string", "example": "Acme Corporation" },
          "slug": { "type": "string", "example": "acme-corp" }
        }
      },
      "StatusResponse": {
        "type": "object",
        "properties": {
          "service": { "type": "string", "example": "control-plane-api" },
          "version": { "type": "string", "example": "0.1.0" },
          "status": { "type": "string", "example": "ok" },
          "started_at": { "type": "string", "format": "date-time" }
        }
      }
    }
  }
}`
