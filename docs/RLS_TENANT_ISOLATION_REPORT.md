# RLS Tenant Isolation Report — CareQueue

**Date:** 2026-12-01  
**Database Engine:** PostgreSQL 17 (`carequeue_app` `NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS`)

---

## 1. Critical Vulnerability Identified & Remediated

During the Phase 1 audit of `internal/database/db.go`, all 13 tenant-owned tables had the following permissive clause in their RLS policies:
```sql
NULLIF(current_setting('app.current_org_id', true), '') IS NULL
OR organization_id = NULLIF(current_setting('app.current_org_id', true), '')::bigint
```
**Risk:** Any query executed without `app.current_org_id` set (including bugs, un-scoped GORM calls, or background jobs) could read, insert, update, and delete rows across **all** tenant organizations.

### Remediation Implemented
1. **Removed the `IS NULL` bypass** across all 13 tenant-owned tables (`branches`, `departments`, `organization_memberships`, `org_doctors`, `org_patients`, `doctor_schedules`, `schedule_breaks`, `schedule_exceptions`, `appointments`, `appointment_histories`, `queue_entries`, `notifications`, `outbox_events`), plus added fail-closed `FORCE ROW LEVEL SECURITY` on the `doctor_branches` join table scoped via `org_doctors` and `branches`.
2. **Fail-Closed Policy Expression:**
   ```sql
   NULLIF(current_setting('app.current_org_id', true), '')::bigint > 0
   AND organization_id = NULLIF(current_setting('app.current_org_id', true), '')::bigint
   ```
   - Unset or empty `app.current_org_id` -> evaluates to `NULL` (0 rows returned; `INSERT`/`UPDATE` rejected with SQLSTATE `42501`).
   - Zero or negative `app.current_org_id` -> evaluates to `false` (0 rows returned; writes rejected).
   - Non-numeric `app.current_org_id` (e.g. `'not-a-bigint'`) -> `::bigint` cast raises PostgreSQL error (fails closed).
3. **`organization_memberships` Split Policy:**
   - `FOR SELECT`: permits `organization_id = app.current_org_id` **OR** `user_id = app.current_user_id` (transaction-local via `database.WithUserTx` during `Login`, `VerifyOTP`, `Me`, `ListMyOrganizations`), allowing users to see only their own memberships across organizations.
   - `FOR INSERT`, `FOR UPDATE`, `FOR DELETE`: strictly require `app.current_org_id > 0` and `organization_id = app.current_org_id`.
4. **Transaction-Local Context & Pool Safety:**
   - `database.WithTenantTx(db, orgID, fn)` rejects `orgID == 0` at the Go layer and calls `set_config('app.current_org_id', ..., true)` (`is_local = true`), so PostgreSQL automatically clears the setting at transaction commit/rollback.
   - All tenant-scoped handlers in `internal/middleware/auth.go`, `internal/handlers/auth.go`, `internal/handlers/org.go`, `internal/handlers/clinical.go`, and `internal/handlers/platform.go` were audited and wrapped in `WithTenantTx` / `WithUserTx`.
5. **Narrowly Scoped Global Operations (`SECURITY DEFINER`):**
   - `carequeue_claim_outbox_events(batch_limit integer)` (`SET search_path = public, pg_temp`, `GRANT EXECUTE` to `carequeue_app`) atomically claims due `outbox_events` across orgs using `FOR UPDATE SKIP LOCKED` and marks them `processing`; subsequent delivery updates run inside `WithTenantTx(db, ev.OrganizationID, ...)`.
   - `carequeue_platform_appointment_count()` (`SET search_path = public, pg_temp`) returns only the aggregate count for `PlatformHandler.Overview` without exposing tenant rows.

---

## 2. Automated Verification (`internal/security_rls_idempotency_test.go`)

| Test Case | What It Proves |
| :--- | :--- |
| `MissingTenantContext` | `SELECT` on all 14 tenant tables/join tables (`doctor_branches` included) without `app.current_org_id` returns 0 rows; `INSERT` fails with `42501`; `UPDATE`/`DELETE` affect 0 rows; `WithTenantTx(db, 0, ...)` fails closed |
| `InvalidTenantContext` | Non-numeric `app.current_org_id` fails cast; `'0'`, `'-1'`, `''` return 0 rows; HTTP `X-Organization-ID: abc/0/-5` returns `400 Bad Request` |
| `CrossTenantAccessBlocked` | Org A `WithTenantTx` sees 0 Org B rows, cannot `INSERT` into Org B (`42501`), cannot `UPDATE` Org B rows, and receives `403 Forbidden` via HTTP |
| `ConnectionPoolReuseIsolation` | Dedicated `MaxOpenConns=1` pool: Org A tx -> unscoped query on same conn returns 0 rows -> Org B tx sees only Org B rows |
| `ConcurrentMultiOrgIsolation` | 10 concurrent goroutines across Org A and Org B observe zero cross-tenant leakage |
| `OutboxWorkerAndRecovery` | Direct `SELECT` on `outbox_events` returns 0 rows; `carequeue_claim_outbox_events` claims & delivers pending and stale `processing` events; max-attempt failure transitions to `dead_letter` |
