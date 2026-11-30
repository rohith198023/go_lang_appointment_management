# Final Security Audit — CareQueue

**Date:** 2026-12-01  
**Auditor Role:** Principal Backend Engineer, PostgreSQL Security Engineer & SRE  
**Runtime DB Role Verified:** `carequeue_app` (`NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS`)

---

## 1. Executive Summary

This final security audit evaluated CareQueue's multi-tenant PostgreSQL isolation, appointment & idempotency engine, background worker privileges, authentication/RBAC boundaries, and deployment configuration.

Three production-critical security/concurrency defects were discovered and remediated:
1. **Permissive RLS `IS NULL` Bypass (`internal/database/db.go`):** All 13 tenant tables previously allowed unrestricted access whenever `app.current_org_id` was unset. Replaced with strict fail-closed policies (`NULLIF(current_setting('app.current_org_id', true), '')::bigint > 0`), split `organization_memberships` SELECT policy (`app.current_org_id` or `app.current_user_id`), and `SECURITY DEFINER` functions (`carequeue_claim_outbox_events`, `carequeue_platform_appointment_count`) with `SET search_path = public, pg_temp`.
2. **Incomplete `WithTenantTx` Coverage:** Unwrapped tenant queries in `internal/middleware/auth.go`, `internal/handlers/auth.go`, `internal/handlers/org.go`, `internal/handlers/clinical.go`, `internal/handlers/platform.go`, and `internal/worker/outbox.go` were moved inside `WithTenantTx` / `WithUserTx`, and `WithTenantTx(db, 0, ...)` now fails closed.
3. **Idempotency-Key Payload Mismatch (`internal/services/appointments.go`) & Queue/Appointment Lock Inversion (`internal/services/queue.go`):** Added SHA-256 `IdempotencyHash` verification (`ErrIdempotencyConflict` on mismatch), concurrent `idx_appt_org_idempotency` race recovery, and consistent `appointments` -> `queue_entries` `FOR UPDATE` lock ordering.

---

## 2. Security Controls Inventory

| Domain | Control | Status |
| :--- | :--- | :--- |
| **PostgreSQL RLS** | `ENABLE` + `FORCE ROW LEVEL SECURITY` on all 13 tenant tables, fail-closed on missing/invalid/zero `app.current_org_id` | **VERIFIED** (`TestStrictPostgreSQLTenantIsolation`) |
| **Pool Isolation** | Transaction-local `set_config(..., true)` inside `WithTenantTx` / `WithUserTx` | **VERIFIED** (`ConnectionPoolReuseIsolation` on `MaxOpenConns=1`) |
| **RBAC & Session** | JWT `jti` checked against `user_sessions` (`revoked_at IS NULL`), `RequireTenantRole`, `RequireSuperAdmin`, `ChangePassword` revokes all sessions | **VERIFIED** (`TestMultiOrgPatientWorkflows`, `TestMultiOrgSecurityEdgeCases`) |
| **Idempotency** | `(organization_id, idempotency_key)` unique index + SHA-256 `IdempotencyHash` | **VERIFIED** (`TestIdempotencyAndConcurrencyHardening`) |
| **Double-Booking** | `OrgDoctor` `FOR UPDATE` + PostgreSQL `btree_gist` exclusion constraint | **VERIFIED** (`TestMultiTenantHealthcareWorkflows`) |
| **Outbox Worker** | `carequeue_claim_outbox_events` (`FOR UPDATE SKIP LOCKED`) + tenant-scoped updates + 5-min stale `processing` recovery + `dead_letter` | **VERIFIED** (`OutboxWorkerAndRecovery`) |
| **Container & Secrets** | Non-root `appuser` in `Dockerfile`, env-based secrets (`.env.example`), security headers in `deploy/nginx.conf` | **VERIFIED BY INSPECTION** (Docker daemon offline locally) |
