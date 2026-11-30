# Multi-Tenant Security Audit — CareQueue

**Date:** 2026-12-01  
**Database Role Tested:** `carequeue_app` (`NOSUPERUSER`, `NOBYPASSRLS`) in Go integration tests + live Supabase PostgreSQL 17 in Playwright E2E  
**Targets:** [db.go](file:///c:/CLG_Projects/go_lang_appointment_management_system/internal/database/db.go), [auth.go](file:///c:/CLG_Projects/go_lang_appointment_management_system/internal/middleware/auth.go)

---

## 1. Security Controls Verified

| Control | Verification Method | Result | Evidence |
| :--- | :--- | :--- | :--- |
| **PostgreSQL `FORCE ROW LEVEL SECURITY` (`13` tenant tables)** | `go test -count=1 ./...` (`carequeue_app` `NOSUPERUSER NOBYPASSRLS`) | **PASS** | `ok project/internal 24.554s` |
| **Tenant Context (`WithTenantTx`)** | Transaction-local `set_config('app.current_org_id', ?, true)` | **PASS** | Prevents connection-pool context leakage across requests |
| **JWT + Session Validation & Revocation** | `RequireAuth` checks `user_sessions.revoked_at IS NULL AND expires_at > NOW()` + `REL-04` | **PASS** | Invalid/expired JWT returns `401` and redirects to `/login` |
| **`X-Organization-ID` Authorization** | `RequireTenantRole` verifies active org + active membership + role (`SEC-01d`) | **PASS** | Spoofed `X-Organization-ID` returns `403 Forbidden` |
| **Cross-Org Data & Mutation Isolation** | `SEC-01a/b/c` (Org A Owner queries/deletes Org B patients, appointments, schedules) | **PASS** | Org B records absent; `DELETE /schedules/:id` returns `404` |
| **Frontend State Clearing on Org Switch** | `SEC-01e` (`OrgScopedPatientWorkspace` `key={activeOrgId}`) | **PASS** | Zero Org A doctor/appointment rows after switching to Org B |
| **Direct URL RBAC Guard** | `SEC-01f` (Patient navigates to `/org/schedules` and `/desk`) | **PASS** | Redirected to `/patient` |
| **Rate Limiting** | `routes.go` (`loginLimiter` 20/min, `otpReqLimiter` 10/min, `otpVerifyLimiter` 15/min, `orgRegLimiter` 10/min) | **PASS** | Verified in `routes.go` |

---

## 2. Architectural Note on RLS Policy Semantics

In [db.go](file:///c:/CLG_Projects/go_lang_appointment_management_system/internal/database/db.go#L149-L157), `tenant_isolation_*` policies permit queries when `app.current_org_id` is unset (`NULLIF(current_setting('app.current_org_id', true), '') IS NULL`) so global authentication, public discovery, and outbox worker queries can execute, while every tenant-scoped operation enters `WithTenantTx(db, orgID, ...)` where `app.current_org_id` is strictly bound for the transaction.
