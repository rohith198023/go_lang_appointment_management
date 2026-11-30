# Organization Membership & Switching Flow — CareQueue

## 1. Accessible Organizations (`GET /api/v1/auth/organizations`)
Returns all active `OrganizationMembership` records (with preloaded `Organization.Branches` and `Branch`) for the authenticated user, plus the session's current `active_org_id`. Suspended organizations and inactive memberships are excluded.

## 2. Selecting & Switching Organizations
- **Endpoints:** `POST /api/v1/auth/select-organization` and `POST /api/v1/auth/switch-organization` (body: `{"organization_id": <id>}`).
- **Backend Validation:**
  1. `RequireAuth` validates JWT, session `token_jti` (`revoked_at IS NULL`), and `User.Status == 'active'`.
  2. Handler verifies an active `OrganizationMembership` for `(organization_id, user_id)` and that `Organization.Status == 'active'` (returns `403 Forbidden` otherwise).
  3. Revokes the previous `UserSession` and issues a fresh session-backed JWT scoped to the new `active_org_id`.
- **Frontend State Clearing:**
  - `OrganizationSwitcher` (`AppShell`) calls `switchOrganization(orgId)`.
  - `App.tsx` keys `PatientWorkspacePage` by `activeOrgId` (`key={activeOrgId || 'no-org'}`), and `AppShell` clears and reloads notifications on `activeOrgId` change—ensuring zero stale data from the previous organization remains in memory.

## 3. Joining Another Organization (`POST /api/v1/org/join-patient`)
An authenticated user on `/no-organization` can search active organizations (`GET /api/v1/public/organizations`) and enroll as a `patient` (`OrganizationMembership` + `OrgPatient`) without creating a duplicate `User` account.
