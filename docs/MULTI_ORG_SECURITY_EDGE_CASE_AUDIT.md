# Multi-Organization Security Edge-Case Audit — CareQueue

**Date:** 2026-11-30  
**Database Role:** `carequeue_app` (`NOSUPERUSER`, `NOBYPASSRLS`) with `FORCE ROW LEVEL SECURITY`  

---

## 1. Hardening Fixes Implemented During Audit

1. **Atomic Session Rotation on Concurrent Org Switch (`internal/handlers/auth.go:SwitchOrganization`)**
   - **Edge Case:** Two concurrent `POST /api/v1/auth/switch-organization` requests using the same JWT could previously both rotate and mint new sessions.
   - **Fix:** Added `Where("token_jti = ? AND revoked_at IS NULL", jti)` with `RowsAffected == 0` check returning `401 Session already rotated or revoked`.
2. **Concurrent Patient Enrollment Serialization & Partial Unique Index (`internal/handlers/clinical.go:JoinOrganizationAsPatient`, `internal/database/db.go`)**
   - **Edge Case:** Simultaneous `POST /api/v1/org/join-patient` requests for the same `(organization_id, user_id)` could race on `OrganizationMembership` / `OrgPatient` creation.
   - **Fix:** Locked the `User` row (`FOR UPDATE`) inside `JoinOrganizationAsPatient` and added partial unique index `uq_org_patient_user` on `org_patients (organization_id, user_id) WHERE user_id IS NOT NULL AND deleted_at IS NULL`.

---

## 2. Executed Security Edge-Case Tests (`TestMultiOrgSecurityEdgeCases` + `TestEnterpriseHardening`)

| Area | Edge Case Tested | Expected Result | Actual Result & Evidence |
| :--- | :--- | :--- | :--- |
| **Account Status / OTP** | `pending_verification` user attempts `POST /auth/login` | `401 Unauthorized` | **PASS** (`status=401`) |
| **OTP Limits** | Resend within 60s & 5 wrong OTP attempts | `429` cooldown, `401`/`429` lockout | **PASS** (`TestEnterpriseHardening`) |
| **Concurrent Enrollment** | 2 simultaneous `POST /api/v1/org/join-patient` for same org | Both `200 OK`, exactly `1` membership & `1` `OrgPatient` | **PASS** (`mem=1 pat=1`) |
| **Concurrent Org Switch** | 2 simultaneous `POST /auth/switch-organization` with same JWT | Exactly `1` `200 OK` and `1` `401 Unauthorized` | **PASS** (`[200, 401]`) |
| **Old JWT After Switch** | Reuse old JWT on `GET /api/v1/auth/me` after switching org | `401 Session expired or revoked` | **PASS** (`status=401`) |
| **Authorization (RBAC)** | Patient calls `/org/patients`, `/org/members/:id`, `/org/queues/call-next` | `403 Forbidden` on all 3 | **PASS** (`403`, `403`, `403`) |
| **Cache Isolation** | Frontend `PatientWorkspacePage` & `AppShell` notifications on `activeOrgId` change | Keyed by `activeOrgId` (`key={activeOrgId}`), notifications cleared & refetched | **PASS** (`App.tsx`, `AppShell.tsx`) |

---

## 3. Command Evidence
- `go test -count=1 -v -run "TestMultiOrgPatientWorkflows|TestMultiOrgSecurityEdgeCases" ./internal/...` → `PASS ok project/internal 4.992s`
