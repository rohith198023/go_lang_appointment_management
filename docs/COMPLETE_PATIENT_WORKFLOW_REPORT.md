# Complete Patient Workflow Report — CareQueue

**Date:** 2026-12-01  
**Target:** [PatientWorkspacePage.tsx](file:///c:/CLG_Projects/go_lang_appointment_management_system/frontend/src/pages/patient/PatientWorkspacePage.tsx), [OrganizationSelectorPage.tsx](file:///c:/CLG_Projects/go_lang_appointment_management_system/frontend/src/pages/auth/OrganizationSelectorPage.tsx), [SignupPage.tsx](file:///c:/CLG_Projects/go_lang_appointment_management_system/frontend/src/pages/auth/SignupPage.tsx)  
**Test Evidence:** [acceptance.spec.ts](file:///c:/CLG_Projects/go_lang_appointment_management_system/frontend/e2e/acceptance.spec.ts), [detailed-results.json](file:///c:/CLG_Projects/go_lang_appointment_management_system/frontend/e2e/detailed-results.json)

---

## 1. Verified Patient Journey Checkpoints

| Checkpoint | Scenario | Expected | Actual (Observed) | HTTP / DB Evidence | Status |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `PAT-01` | Multi-org login → `/select-organization` → Select Org A → Select Branch A1 | Redirects to `/select-organization`, then `/patient`; Branch A1 lists only Branch A1's doctor (`Dr. Alpha One`), hiding Branch A2's `Dr. Alpha Two` | Doctor dropdown contained only `Dr. Alpha One (Cardiology)` | `200 OK` on `/public/organizations/:orgId/doctors?branch_id=` | **PASS** |
| `AVAIL-01..06` | Past date, Holiday, Leave, Wrong Branch, Multi-Shift + Break, Fully Booked | Accurate slots (`9` on Monday, break `10:30` excluded) and exact empty-state reasons | All 6 availability states rendered exact backend reasons and slot lists | `200 OK`, `schedule_exceptions`, `doctor_branches` | **PASS** |
| `PAT-02` | Book `09:00 - 09:30` with notes, verify DB, reload page, attempt duplicate booking | `201 Created`, persisted in `appointments`, survives `page.reload()`, slot removed from UI, API re-book returns `409` | Booked `id=14`, persisted after reload, slot disappeared, re-book returned `409` | `201 / 409`, `appointments id=14 status=confirmed` | **PASS** |
| `HARD-03` | Reschedule appointment via modal & cancel appointment via `ConfirmDialog` | Reschedule `200`, Cancel `200` | `"Appointment rescheduled"` & `"Appointment cancelled"` toasts shown | `200 / 200` | **PASS** |
| `SEC-01` | Switch from Org A to Org B via `/select-organization` | Zero Org A doctor/appointment rows remain in UI | `Dr. Alpha One` count `0` after switching to Org B | `200 OK` | **PASS** |

---

## 2. Findings Fixed for Patient Workflow

- **Severity:** High — `ListPublicOrgDoctors` omitted `.Preload("Branches")`, leaving the Branch selector empty (`No branches`). Fixed in [clinical.go](file:///c:/CLG_Projects/go_lang_appointment_management_system/internal/handlers/clinical.go); proved by `PAT-01`.
- **Severity:** High — Re-selecting the active organization wiped `branches` without re-fetching, and concurrent `/slots` requests lacked sequence cancellation. Fixed in [PatientWorkspacePage.tsx](file:///c:/CLG_Projects/go_lang_appointment_management_system/frontend/src/pages/patient/PatientWorkspacePage.tsx); proved by `PAT-01`, `PAT-02`, `AVAIL-01..06`.
- **Severity:** Medium — `Input` and `Select` omitted `useId()` fallback `id`s. Fixed in [Input.tsx](file:///c:/CLG_Projects/go_lang_appointment_management_system/frontend/src/components/ui/Input.tsx).
