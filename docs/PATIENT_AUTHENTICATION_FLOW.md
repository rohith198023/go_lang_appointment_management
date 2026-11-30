# Patient Authentication Flow — CareQueue

## 1. Global Identity & Multi-Org Model
A patient has **one global `User` account** (`users.email` unique). Access to each hospital or clinic is governed by `OrganizationMembership` (`role = 'patient'`, `status = 'active'`) and an organization-scoped `OrgPatient` record.

## 2. Registration Flow (`POST /api/v1/auth/register`)
1. Patient opens `/signup` (`SignupPage`), searches active organizations (`GET /api/v1/public/organizations`), and fills in **Healthcare Organization**, **Full Name**, **Email**, **Phone**, **Password**, and **Confirm Password**.
2. Backend validates inputs, checks password confirmation, and inside a transaction:
   - Checks whether `email` already exists. If it does (or on concurrent unique-constraint conflict), returns a **generic error** without leaking account existence.
   - Creates `User` (`is_super_admin = false`, bcrypt password hash).
   - Verifies the selected `organization_id` is `active` and creates `OrganizationMembership` (`patient`) + `OrgPatient`.
3. Patient proceeds to `/login` (`LoginPage`) using Password or Email OTP (`POST /api/v1/auth/otp/request` + `POST /api/v1/auth/otp/verify`).

## 3. Login Flow (`POST /api/v1/auth/login` / `POST /api/v1/auth/otp/verify`)
1. Backend validates credentials and loads only **active** memberships belonging to **active** organizations (`filterActiveMemberships`).
2. `issueSessionResponse` determines initial `active_org_id`:
   - **Case A — Exactly 1 active organization:** `active_org_id` is auto-selected; frontend redirects directly to `/patient`.
   - **Case B — Multiple (>1) active organizations:** `active_org_id` is `null`; frontend redirects to `/select-organization` (`OrganizationSelectorPage`).
   - **Case C — Zero (0) active organizations:** `active_org_id` is `null`; frontend redirects to `/no-organization` (`NoOrganizationPage`) to search and join an active clinic.

## 4. Security Guarantees
- Client-supplied `X-Organization-ID` is never trusted on its own: `middleware.RequireTenantRole` verifies active `Organization.Status == 'active'`, active `OrganizationMembership`, and role on every `/api/v1/org/*` request, and `database.WithTenantTx` enforces PostgreSQL `FORCE ROW LEVEL SECURITY` under `carequeue_app` (`NOBYPASSRLS`).
