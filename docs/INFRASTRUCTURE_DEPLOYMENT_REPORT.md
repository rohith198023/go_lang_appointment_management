# Infrastructure & Deployment Report — CareQueue

**Date:** 2026-12-01  
**Scope:** Docker Compose, PostgreSQL role isolation, non-root container execution, environment-based secrets, health/readiness probes, graceful shutdown, and CI/CD pipeline.

---

## 1. Container & Compose Architecture

| Component | File | Security & Reliability Controls |
| :--- | :--- | :--- |
| **Backend (`carequeue-api`)** | `Dockerfile` | Multi-stage Alpine build (`CGO_ENABLED=0`), non-root `appuser:appgroup`, `HEALTHCHECK` on `/health/live`, `EXPOSE 5678` |
| **Frontend (`nginx`)** | `frontend/Dockerfile`, `deploy/nginx.conf` | Multi-stage Vite build + Nginx reverse proxy for `/api/` and `/health/`, security headers (`X-Frame-Options`, `X-Content-Type-Options`, `Referrer-Policy`) |
| **PostgreSQL 17** | `docker-compose.yml`, `deploy/postgres-init/01-app-role.sql` | Initializes non-superuser `carequeue_app` (`NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS`), `pg_isready` healthcheck, persistent `pgdata` volume |
| **Compose Hardening** | `docker-compose.yml` | `restart: unless-stopped` on all services; `backend` healthcheck on `/health/ready`; `frontend` depends on `backend` (`condition: service_healthy`) |

---

## 2. Runtime & Pool Configuration

- **Non-superuser runtime role:** `DSN` connects as `carequeue_app` (`NOBYPASSRLS`); `MIGRATE_DSN` connects as `postgres` only during startup `database.Connect(cfg)` and is immediately closed once migrations finish (`internal/database/db.go`).
- **Connection pool:** `SetMaxOpenConns(25)`, `SetMaxIdleConns(10)`, `SetConnMaxLifetime(5 * time.Minute)`, `PreferSimpleProtocol: true`.
- **Health & Readiness:**
  - `GET /health/live` — liveness probe (`200 OK` JSON).
  - `GET /health/ready` — executes `sqlDB.Ping()`, returns `200 OK` with pool stats (`db_open_connections`, `db_in_use`, `db_idle`) or `503 Service Unavailable` when DB is unreachable.
  - `GET /metrics` — Prometheus-format counters & gauges (`carequeue_http_requests_total`, `carequeue_http_errors_total`, `carequeue_booking_success_total`, `carequeue_booking_conflict_total`, `carequeue_outbox_delivered_total`, `carequeue_outbox_dead_letter_total`, `carequeue_db_open_connections`).
- **Graceful shutdown (`main.go`):** Listens for `SIGINT` / `SIGTERM`, cancels the outbox worker context (`cancelWorker()`), calls `app.ShutdownWithTimeout(5 * time.Second)`, and closes `sqlDB`.
- **Environment-based secrets:** `.env.example` documents `DSN`, `MIGRATE_DSN`, `JWT_SECRET`, `CORS_ORIGINS`, `SMTP_*`. No production secrets are hardcoded in source.

---

## 3. CI/CD Pipeline (`.github/workflows/ci.yml`)

Linux CI (`ubuntu-latest` + `postgres:17` service) executes:
1. `gofmt` verification (`test -z "$(gofmt -l internal main.go)"`)
2. `go vet ./...`
3. `go test -count=1 ./...`
4. `go test -race -v ./internal/...`
5. `go build ./...`
6. Frontend TypeScript check (`npx tsc --noEmit`)
7. Frontend lint (`npm run lint`)
8. Frontend production build (`npm run build`)
9. Playwright E2E tests (`e2e` job starting PostgreSQL 17, `carequeue-api`, Vite dev server, and `npx playwright test`)

---

## 4. Local Verification vs. Infrastructure-Blocked Checks

| Check | Status on Windows Host | Notes |
| :--- | :--- | :--- |
| `gofmt -l internal main.go` | **PASSED** | Zero formatting diffs |
| `go vet ./...` | **PASSED** | Zero vet warnings |
| `go test -count=1 ./internal/...` | **PASSED** | Executed against local PostgreSQL 17 (`carequeue_app` `NOBYPASSRLS`) |
| `npx tsc --noEmit`, `npm run lint`, `npm run build` | **PASSED** | 0 TS errors, 0 lint errors, Vite production bundle built |
| `go test -race ./...` | **BLOCKED locally** | 32-bit MinGW `cc1.exe` on Windows does not support `-race`; configured in Linux CI |
| `docker compose up --build` | **BLOCKED locally** | `dockerDesktopLinuxEngine` daemon is offline on Windows host; must be verified on Linux/CI |
