# Staging Deployment Guide — CareQueue

## 1. Prerequisites
- Docker Engine `24+` and Docker Compose `v2+` (or Go `1.24.4`, Node `24+`, PostgreSQL `17` for bare-metal staging).
- Non-superuser PostgreSQL runtime role `carequeue_app` (`NOSUPERUSER NOBYPASSRLS`) provisioned via [01-app-role.sql](file:///c:/CLG_Projects/go_lang_appointment_management_system/deploy/postgres-init/01-app-role.sql).

## 2. Environment Configuration
Copy `.env.example` to `.env` and populate staging secrets:
```bash
PORT=:5678
CORS_ORIGINS=https://staging.carequeue.example
DSN=postgres://carequeue_app:<APP_PW>@postgres:5432/healthcare_db?sslmode=disable
MIGRATE_DSN=postgres://postgres:<ADMIN_PW>@postgres:5432/healthcare_db?sslmode=disable
JWT_SECRET=<256-BIT-RANDOM-HEX>
SMTP_HOST=<SMTP_HOST>
SMTP_PORT=587
SMTP_USER=<SMTP_USER>
SMTP_PASS=<SMTP_PASS>
SMTP_FROM=noreply@carequeue.example
```

## 3. Deploying with Docker Compose
```bash
docker compose up --build -d
docker compose ps
```
- **Backend:** Non-root `appuser` (`Dockerfile`), listening on `:5678`, `HEALTHCHECK` on `GET /health/live`.
- **Frontend & Reverse Proxy:** `nginx:1.27-alpine` serving built Vite assets on `:8080`, proxying `/api/` and `/health/` to `backend:5678` ([nginx.conf](file:///c:/CLG_Projects/go_lang_appointment_management_system/deploy/nginx.conf)).
- **Database:** `postgres:17-alpine` with persistent `pgdata` volume and `pg_isready` healthcheck.

## 4. Post-Deploy Verification
```bash
curl -f http://localhost:5678/health/live
curl -f http://localhost:5678/health/ready
curl -f http://localhost:8080/api/v1/public/organizations
```
