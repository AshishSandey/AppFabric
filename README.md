# AppFabric — The Multi-Tenant Business Platform

> The turnkey control plane and application fabric that software businesses run on. Open-source runtime primitives + proprietary SaaS control plane.

Built by [**Company**](https://github.com/AshishSandey/Company).  
Identity & Access Management: [**AppFabric-IAM**](https://github.com/AshishSandey/AppFabric-IAM).

---

## Core Capabilities

- **Multi-Tenant Control Plane:** Tenant lifecycle management (`POST /api/v1/tenants`), quota enforcement, and tier routing.
- **Keycloak-Compatible Identity:** Automated realm provisioning, seeded tenant admins, and OIDC discovery via [AppFabric-IAM](https://github.com/AshishSandey/AppFabric-IAM).
- **Web Console Dashboard:** High-performance React 19 + Vite console for managing tenants, viewing system status, and monitoring health.
- **Pure Go Standard Library:** Zero framework bloat; 100% Go `net/http` for speed, maintainability, and microsecond-level latency.

---

## Repository Structure

```
cmd/
  server/                         Control plane API server entrypoint (main.go)
internal/
  api/                            HTTP route handlers (tenants, health, status)
  tenant/                         Tenant domain model, memory store, and service
  iam/                            Integration adapter for Keycloak multi-tenant IAM
web/                              React 19 + Vite + TypeScript web console
infra/                            Terraform IaC (VPC, GKE Autopilot, Postgres, Redis)
docker-compose.yml                Local Keycloak identity service
```

---

## Getting Started

### 1. Prerequisites
- Go 1.22+
- Node.js 20+
- Docker Desktop

### 2. Start Keycloak Identity Provider
```bash
docker compose up -d
```

### 3. Run the Go Control Plane API
```bash
go run ./cmd/server
```
The API starts on port `:8080`:
- **Interactive Swagger UI:** `http://localhost:8080/docs` (or `/swagger`)
- **OpenAPI 3.0 Spec JSON:** `http://localhost:8080/docs/openapi.json`
- **Health check:** `GET http://localhost:8080/healthz`
- **Status:** `GET http://localhost:8080/api/v1/status`
- **Tenants API:** `POST /api/v1/tenants`, `GET /api/v1/tenants`

### 4. Run the Web Console
```bash
cd web
npm install
npm run dev
```

### 5. Running Tests
```bash
go test -v ./...
cd web && npm run build
```
