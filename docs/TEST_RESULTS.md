# Integration & Multi-Organization Patient Test Results

**Date:** 2026-11-30  
**Database Role:** `carequeue_app` (`NOSUPERUSER`, `NOBYPASSRLS`) with `FORCE ROW LEVEL SECURITY`  

---

## 1. Go Backend & PostgreSQL Integration Suite (`go test -count=1 -v ./internal/...`)

| Suite | Duration | Result |
| :--- | :--- | :--- |
| `TestMultiTenantHealthcareWorkflows` | `2.01s` | **PASS** |
| `TestAuditSecurityAndConcurrency` | `1.85s` | **PASS** |
| `TestEnterpriseHardening` | `2.14s` | **PASS** |
| `TestFailureRecoveryAndOutbox` | `2.66s` | **PASS** |
| `TestMultiOrgPatientWorkflows` (Tests 1–12) | `2.64s` | **PASS** |

**Total:** `PASS ok project/internal 12.327s`

### Multi-Org Patient Scenarios Verified (`TestMultiOrgPatientWorkflows`)
1. **Test 1:** Patient registers with Apollo Hospital → creates 1 global `User`, 1 `OrganizationMembership` (`patient`), and 1 `OrgPatient`.
2. **Test 2:** Patient with 1 org logs in → `active_org_id` auto-selected (`apolloID`).
3. **Test 3:** Patient joins 3 orgs (Apollo, Sunrise, Metro) and logs in → `memberships` = 3, `active_org_id` = `nil` (triggers Organization Selector).
4. **Test 4 & 11:** Patient switches from Apollo to Sunrise → new `active_org_id` applied and Apollo appointments are not returned under Sunrise.
5. **Test 5:** Switch to unjoined org → `403 Forbidden`.
6. **Test 6:** Cross-tenant `X-Organization-ID` header access → `403 Forbidden`.
7. **Test 7:** Patient with 0 memberships → `memberships` = `[]`, `active_org_id` = `nil` (triggers Join Organization flow).
8. **Test 8:** Suspended organization → `403 Forbidden`.
9. **Test 9:** Membership revoked (`inactive`) mid-session → `403 Forbidden` on next request.
10. **Test 10:** Concurrent registration for same email → exactly 1 `User` created, generic non-leaking error returned.
11. **Test 12:** Existing Doctor, Receptionist, Org Owner/Admin, and Super Admin flows continue working.

---

## 2. Static Checks & Frontend Build
- `gofmt -l internal main.go` — **PASS** (0 unformatted files)
- `go vet ./...` — **PASS**
- `go build ./...` — **PASS**
- `cd frontend && npx tsc --noEmit` — **PASS**
- `cd frontend && npm run lint` — **PASS** (0 errors, 24 warnings)
- `cd frontend && npm run build` — **PASS**
