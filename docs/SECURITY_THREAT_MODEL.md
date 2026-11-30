# Security Threat Model — CareQueue

## 1. Trust Boundaries
1. **Untrusted Internet → Reverse Proxy (`deploy/nginx.conf`):** Enforces security headers (`X-Frame-Options`, `X-Content-Type-Options`, `Referrer-Policy`) and routes `/api/*` to Fiber.
2. **API Gateway / Middleware (`internal/middleware/auth.go`):**
   - `RequireAuth`: Validates HS256 JWT signature, expiration, active `UserSession` (`revoked_at IS NULL`), and `User.Status == 'active'`.
   - `RequireTenantRole`: Resolves `X-Organization-ID` or session `active_org_id`, verifies `Organization.Status == 'active'`, verifies active `OrganizationMembership` for `(organization_id, user_id)`, and enforces RBAC role.
   - `RequireSuperAdmin`: Enforces `user.IsSuperAdmin == true`.
3. **Application → PostgreSQL 17 (`carequeue_app` role):**
   - Runtime role has `NOSUPERUSER` and `NOBYPASSRLS`.
   - `database.WithTenantTx` sets transaction-local `app.current_org_id` (`set_config(..., true)`), enforced by `FORCE ROW LEVEL SECURITY` on all 13 tenant tables.

## 2. Threat Matrix & Mitigations

| Threat | Mitigation | Verification |
| :--- | :--- | :--- |
| **Cross-Tenant Data Access (IDOR)** | `RequireTenantRole` membership check + `WHERE organization_id = ?` + PostgreSQL `FORCE ROW LEVEL SECURITY` | `TestMultiTenantHealthcareWorkflows` (`403`), `TestAuditSecurityAndConcurrency` (RLS `0` rows) |
| **Connection Pool Context Leak** | `set_config('app.current_org_id', ..., true)` is transaction-local (`is_local = true`) | Resets automatically on `COMMIT`/`ROLLBACK` |
| **Mass Assignment Privilege Escalation** | Explicit request DTOs in `Register`, `AddMember`, `UpdateProfile` (`IsSuperAdmin` never bound) | `TestEnterpriseHardening` (`is_super_admin=true` ignored) |
| **Double Booking / Race Conditions** | `FOR UPDATE` lock on `org_doctors` + PostgreSQL `no_overlapping_doctor_appointments` GIST exclusion constraint + `Idempotency-Key` | `TestMultiTenantHealthcareWorkflows` (1 `201`, 1 `409`), `TestEnterpriseHardening` |
| **OTP Brute-Force & Replay** | `crypto/rand` 5-digit OTP, `bcrypt` hash, 5-min expiry, 60s resend cooldown, 5-attempt lockout, single-use `consumed_at` | `TestEnterpriseHardening` (`429` cooldown, 5-attempt lockout) |
| **Stolen JWT After Logout / Password Change** | Stateful `user_sessions.token_jti` revoked on `/auth/logout` and `/auth/change-password` | `TestAuditSecurityAndConcurrency` & `TestEnterpriseHardening` (`401`) |
| **Cross-Patient History / Doctor Queue Tampering** | Ownership checks in `GetAppointmentHistory`, `verifyDoctorQueueOwnership`, `DeleteDoctorSchedule` | `TestAuditSecurityAndConcurrency` (`403`) |
