# Patient Workflow & Availability Engine Test Report — CareQueue

**Date:** 2026-12-01  
**Target:** [PatientWorkspacePage.tsx](file:///c:/CLG_Projects/go_lang_appointment_management_system/frontend/src/pages/patient/PatientWorkspacePage.tsx), [OrganizationSelectorPage.tsx](file:///c:/CLG_Projects/go_lang_appointment_management_system/frontend/src/pages/auth/OrganizationSelectorPage.tsx)  
**Test Spec:** [acceptance.spec.ts](file:///c:/CLG_Projects/go_lang_appointment_management_system/frontend/e2e/acceptance.spec.ts) (`2 & 4. Patient Browser Workflow & Availability Engine` + `7. Reliability`)

---

## 1. Patient End-to-End Browser Journey

| Step / ID | Scenario | Role | Expected Result | Actual Result | HTTP / API | DB Verification | Status |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| `PAT-01` | Multi-org login → `/select-organization` → Select Org A → Select Branch A1 | Patient | Redirects to `/select-organization`, enters `/patient`, Branch A1 shows only `Dr. Alpha One` (hides Branch A2's `Dr. Alpha Two`) | Doctor dropdown contained only `Dr. Alpha One (Cardiology)` | `200` on `/public/organizations/:orgId/doctors?branch_id=` | `doctor_branches` | **PASS** |
| `AVAIL-01` | Select past date (`yesterday`) | Patient | `0` slots + past-date explanation | Displayed `"Cannot view or book slots for a past date."` | `200` | — | **PASS** |
| `AVAIL-02` | Select holiday Monday | Patient | `0` slots + `"Clinic is closed for a holiday."` | Exact message displayed in UI | `200` | `schedule_exceptions (holiday)` | **PASS** |
| `AVAIL-03` | Select doctor leave Monday | Patient | `0` slots + `"Doctor is on leave."` | Exact message displayed in UI | `200` | `schedule_exceptions (leave)` | **PASS** |
| `AVAIL-04` | Query doctor at unassigned branch | Public / Patient | `0` slots + `"Doctor does not work at this branch."` | `{"slots":[],"reason":"Doctor does not work at this branch."}` | `200` | `doctor_branches` | **PASS** |
| `AVAIL-05` | Select normal working Monday (`09:00–12:00` excl. `10:30–11:00` + `13:00–15:00`) | Patient | `9` slots returned, `10:30` break excluded | `9` slots rendered (`09:00 - 09:30` through `14:30 - 15:00`) | `200` | `doctor_schedules` + `schedule_breaks` | **PASS** |
| `PAT-02` | Select `09:00 - 09:30`, enter notes `"E2E annual cardiology checkup"`, book, reload, re-book | Patient | `201 Created`, appears in table, persists after `page.reload()`, slot removed from UI, API re-book rejected `409` | Booked `id=14`, persisted after reload, slot disappeared, Patient 2 re-book returned `409` | `201` / `409` | `appointments id=14 status=confirmed` | **PASS** |
| `AVAIL-06` | Book all `2` slots on short Wednesday shift (`09:00–10:00`) | Patient | `0` slots remaining + `"All slots are booked."` | Exact message displayed in UI | `200` | `2/2` confirmed appointments | **PASS** |
| `REL-02` | Double-click `Book selected slot` button | Patient | Button disables during flight; only `1` `POST` sent | `POST count=1`, `"Appointment booked successfully"` | `201` | `1` row created | **PASS** |
| `REL-03` | Network failure (`route.abort('failed')`) during booking | Patient | Error toast shown, button re-enabled, no orphan row | `"Booking failed"` toast shown | Aborted | `0` orphan rows | **PASS** |

---

## 2. Defects Discovered & Repaired During Patient Testing

1. **Missing `Branches` preload in `ListPublicOrgDoctors`:** Fixed in [clinical.go](file:///c:/CLG_Projects/go_lang_appointment_management_system/internal/handlers/clinical.go) so the Branch dropdown in `PatientWorkspacePage` always receives active branches.
2. **State wipe on re-selecting active organization:** Fixed `handleOrgChange` / `handleBranchChange` in [PatientWorkspacePage.tsx](file:///c:/CLG_Projects/go_lang_appointment_management_system/frontend/src/pages/patient/PatientWorkspacePage.tsx) to no-op when the selected value has not changed, and added `slotReqSeq` to ignore stale `/slots` responses.
3. **Past-date reason precedence:** Added explicit `targetDate.Before(todayMidnight)` check in `CalculateAvailableSlotsWithReason` ([scheduling.go](file:///c:/CLG_Projects/go_lang_appointment_management_system/internal/services/scheduling.go)).
4. **Screenshot Evidence:** [patient_slots_loaded.png](file:///c:/CLG_Projects/go_lang_appointment_management_system/frontend/e2e/screenshots/patient_slots_loaded.png).
