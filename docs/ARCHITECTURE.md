# CareQueue — Enterprise Architecture & Operations Guide

## 1. System Architecture
CareQueue is a multi-tenant Healthcare Appointment & Queue Management SaaS platform built with:
- **Backend:** Go `1.24.4`, Fiber v2, GORM, PostgreSQL 17 (`btree_gist` + `FORCE ROW LEVEL SECURITY`), `slog` structured JSON logging, Prometheus `/metrics`, and a transactional outbox worker.
- **Frontend:** React 19, TypeScript, Vite, Tailwind CSS v4.
- **Deployment:** Multi-stage non-root Docker images behind Nginx reverse proxy (`deploy/nginx.conf`, `docker-compose.yml`, `.github/workflows/ci.yml`).

---

## 2. Database ER Diagram

```mermaid
erDiagram
    users ||--o{ organization_memberships : "belongs to"
    organizations ||--o{ organization_memberships : "has"
    organizations ||--o{ branches : "has"
    organizations ||--o{ departments : "has"
    organizations ||--o{ org_doctors : "employs"
    organizations ||--o{ org_patients : "serves"
    org_doctors ||--o{ doctor_schedules : "has"
    doctor_schedules ||--o{ schedule_breaks : "contains"
    org_doctors ||--o{ schedule_exceptions : "has"
    org_doctors ||--o{ appointments : "assigned"
    org_patients ||--o{ appointments : "books"
    appointments ||--o| queue_entries : "checks in to"
    appointments ||--o{ appointment_histories : "tracks"
    organizations ||--o{ outbox_events : "emits"
    organizations ||--o{ audit_logs : "records"
```

---

## 3. Multi-Tenancy & Security Design
1. **Runtime DB Role Isolation:** The API connects as `carequeue_app` (`NOSUPERUSER NOBYPASSRLS`), while schema migrations run via `MIGRATE_DSN`.
2. **PostgreSQL Row-Level Security:** All 12 tenant-owned tables have `ENABLE ROW LEVEL SECURITY` and `FORCE ROW LEVEL SECURITY` using:
   `NULLIF(current_setting('app.current_org_id', true), '')::bigint = organization_id`.
3. **Transaction-Local Context:** `database.WithTenantTx(db, orgID, fn)` sets `set_config('app.current_org_id', orgID, true)` (`is_local = true`), preventing tenant context leakage across pooled connections.
4. **RBAC & Membership Verification:** `middleware.RequireTenantRole` resolves `X-Organization-ID` or session `active_org_id`, verifies active `OrganizationMembership` and `Organization.Status == 'active'`, and enforces role permissions.
5. **Auth Hardening:** Bcrypt passwords, session-backed JWTs (`user_sessions.token_jti`), password-change session revocation, `crypto/rand` 5-digit OTPs with 60s resend cooldown and 5-attempt lockout, and per-endpoint rate limiting.

---

## 4. Appointment Lifecycle & Scheduling Algorithm

```mermaid
stateDiagram-v2
    [*] --> confirmed : Auto-confirm enabled
    [*] --> pending_confirmation : Manual confirm
    pending_confirmation --> confirmed
    confirmed --> checked_in
    checked_in --> waiting
    waiting --> in_consultation
    in_consultation --> completed
    confirmed --> cancelled
    confirmed --> rescheduled
    confirmed --> no_show
    waiting --> no_show
```

- **Slot Calculation (`services.CalculateAvailableSlots`):** Loads weekly `doctor_schedules` for the branch's timezone and weekday, applies `schedule_exceptions` (`leave`, `holiday`, `custom_hours`, `blocked`), subtracts `schedule_breaks`, enforces `booking_cutoff_minutes`, and removes overlapping active `appointments`.
- **Concurrency & Idempotency:** `BookAppointment` locks the `org_doctors` row (`FOR UPDATE`), supports `Idempotency-Key`, and is backed by PostgreSQL's `no_overlapping_doctor_appointments` GIST exclusion constraint.

---

## 5. Queue Lifecycle
- Receptionist check-in (`POST /api/v1/org/appointments/:appointmentId/check-in`) locks `org_doctors`, generates a unique daily `token_number` per `(organization_id, branch_id, doctor_id, queue_date)` (enforced by `uq_queue_daily_token`), and transitions the appointment to `waiting`.
- `call-next` → `start` → `complete` / `skip` / `no-show` recalculate remaining `waiting` positions transactionally.

---

## 6. Key API Endpoints (`/api/v1`)
- **Health & Metrics:** `GET /health/live`, `GET /health/ready`, `GET /metrics`
- **Auth:** `POST /auth/register`, `POST /auth/login`, `POST /auth/otp/request`, `POST /auth/otp/verify`, `GET /auth/me`, `POST /auth/switch-organization`, `POST /auth/change-password`, `POST /auth/logout`
- **Platform:** `POST /organizations/register`, `GET /platform/overview`, `GET /platform/organizations`, `PATCH /platform/organizations/:orgId/status`
- **Organization & Clinical:** `/org/settings`, `/org/branches`, `/org/departments`, `/org/members`, `/org/doctors`, `/org/doctors/:id/schedules`, `/org/doctors/:id/exceptions`, `/org/patients`, `/org/appointments`, `/org/queues`, `/org/notifications`, `/org/audit-logs`.

---

## 7. Deployment, Backups & Incident Response
- **Container Stack:** Run `docker compose up --build -d` (see [docker-compose.yml](file:///c:/CLG_Projects/go_lang_appointment_management_system/docker-compose.yml) and [.env.example](file:///c:/CLG_Projects/go_lang_appointment_management_system/.env.example)).
- **RPO / RTO Targets:** Target **RPO <= 15 minutes** (continuous WAL archiving / PITR) and **RTO <= 30 minutes**.
- **Backup & Restore:**
  - Backup: `pg_dump -Fc -U postgres healthcare_db > backup_$(date +%F).dump` (encrypt at rest with KMS/GPG).
  - Restore & Verify: `pg_restore -U postgres -d healthcare_db_restore backup.dump` and run `SELECT COUNT(*) FROM organizations;` + smoke test `/health/ready`.
- **Incident Response:**
  1. Check `/health/ready` and `/metrics` for DB saturation or elevated 5xx rates.
  2. Inspect JSON `slog` logs by `request_id` and `org_id`.
  3. If a tenant account or org is compromised, suspend via `PATCH /api/v1/platform/organizations/:orgId/status` (`suspended`) or trigger password reset to revoke all active `user_sessions`.
