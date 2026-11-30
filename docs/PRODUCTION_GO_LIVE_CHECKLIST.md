# Production Go-Live Checklist — CareQueue

## Launch Gate Decision
**Status:** **HOLD FOR TWO ENVIRONMENT GATES** (Application logic, multi-tenant RLS, concurrency, and failure recovery are verified; Docker Compose container validation and 64-bit Linux `go test -race` CI must execute before production launch.)

## Pre-Launch Blocking Gates
- [ ] **Docker Stack Verification:** Start Docker Desktop / staging Docker host and run `docker compose build --no-cache && docker compose up -d` to verify Nginx reverse proxy, `carequeue_app` init script ([01-app-role.sql](file:///c:/CLG_Projects/go_lang_appointment_management_system/deploy/postgres-init/01-app-role.sql)), and persistent `pgdata` volume across `docker compose restart`.
- [ ] **64-Bit Linux Race-Detector CI:** Push to GitHub and verify `.github/workflows/ci.yml` passes `go test -race -v ./internal/...` on `ubuntu-latest`.

## Security & Secrets
- [ ] Generate a 256-bit random `JWT_SECRET` in the production secrets manager (remove `.env` dev key).
- [ ] Configure production `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASS`, `SMTP_FROM` for OTP and outbox email delivery.
- [ ] Verify PostgreSQL runtime user (`carequeue_app`) has `NOSUPERUSER` and `NOBYPASSRLS`.
- [ ] Confirm `FORCE ROW LEVEL SECURITY` is enabled on all 13 tenant-scoped tables.
- [ ] Restrict `CORS_ORIGINS` to exact production frontend origins.
- [ ] Enable HTTPS / TLS termination at the load balancer or Nginx.

## Observability & Operations
- [ ] Configure Prometheus scrape on `/metrics` and alerts for 5xx spike, `/health/ready` `503`, and `carequeue_outbox_dead_letter_total > 0`.
- [ ] Configure automated encrypted `pg_dump` + WAL archiving (RPO <= 15m) and review [DISASTER_RECOVERY_RUNBOOK.md](file:///c:/CLG_Projects/go_lang_appointment_management_system/docs/DISASTER_RECOVERY_RUNBOOK.md).
