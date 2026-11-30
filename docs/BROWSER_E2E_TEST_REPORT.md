# Browser End-to-End Acceptance Test Report — CareQueue

**Date:** 2026-12-01  
**Environment:** Windows Chromium (Playwright `1.65.1`) → Vite Dev Server (`http://localhost:5173`) → Go Fiber API (`http://127.0.0.1:5678`) → Supabase PostgreSQL 17  
**Suite:** [acceptance.spec.ts](file:///c:/CLG_Projects/go_lang_appointment_management_system/frontend/e2e/acceptance.spec.ts) (`5/5` test groups passed in `3.0m`)

---

## 1. Executive Summary

All 5 browser acceptance test suites (`22` recorded verification checkpoints across Doctor Scheduling, Patient Care Portal, Availability Engine, Receptionist/Doctor Queue Lifecycle, Multi-Tenant Security, and Reliability/Concurrency) **PASSED** in headless Chromium against the live Go backend and PostgreSQL database.

During browser execution, **4 real full-stack defects** that Go unit/integration tests had missed were discovered, repaired, and re-verified:
1. **`Input` & `Select` missing `useId()` label association** ([Input.tsx](file:///c:/CLG_Projects/go_lang_appointment_management_system/frontend/src/components/ui/Input.tsx)) — `<label htmlFor>` was `undefined` when `id`/`name` props were omitted.
2. **`ListPublicOrgDoctors` missing `Branches` preload** ([clinical.go](file:///c:/CLG_Projects/go_lang_appointment_management_system/internal/handlers/clinical.go)) — `res.organization.branches` was empty, causing the Patient Care Portal Branch selector to show `No branches`.
3. **`PatientWorkspacePage` state wipe & stale-response race** ([PatientWorkspacePage.tsx](file:///c:/CLG_Projects/go_lang_appointment_management_system/frontend/src/pages/patient/PatientWorkspacePage.tsx)) — Re-selecting the active org cleared `branches` without re-triggering `useEffect`, and fast/slow `/slots` responses could overwrite newer selections (`slotReqSeq` added).
4. **Past-date availability reason** ([scheduling.go](file:///c:/CLG_Projects/go_lang_appointment_management_system/internal/services/scheduling.go)) — Past dates fell through to `"Doctor has no schedule for this weekday."` instead of `"Cannot view or book slots for a past date."`.

---

## 2. Master Scenario Matrix

| ID | Category | Scenario | Role | Expected Result | Actual Result | HTTP Status | DB Verification | Result |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| `SCHED-01` | Doctor Scheduling | Create valid Monday shift (`09:00–12:00`, break `10:30–11:00`) | Org Owner | `201`, shown under Monday, persisted | `201`, rendered under Monday | `201` | `doctor_schedules id=55` | **PASS** |
| `SCHED-02` | Doctor Scheduling | Create second non-overlapping Monday shift (`13:00–15:00`) | Org Owner | `201`, both Monday shifts visible | `201`, both rendered | `201` | `2` active Monday rows | **PASS** |
| `SCHED-03` | Doctor Scheduling | Reject exact duplicate Monday shift | Org Owner | `409 Conflict` + modal error | `409` + overlap error banner | `409` | No duplicate row | **PASS** |
| `SCHED-04` | Doctor Scheduling | Reject overlapping Monday shift (`11:00–14:00`) | Org Owner | `409 Conflict` + modal error | `409` + overlap error banner | `409` | No overlapping row | **PASS** |
| `SCHED-05` | Doctor Scheduling | Reject invalid time range (`15:00–13:00`) | Org Owner | UI validation blocks; API `400` | UI banner; API `400` | `400` | Not persisted | **PASS** |
| `SCHED-06` | Doctor Scheduling | Reject break outside shift window | Org Owner | UI validation blocks; API `400` | UI banner; API `400` | `400` | Not persisted | **PASS** |
| `SCHED-07` | Doctor Scheduling | Reject overlapping breaks within a shift | Org Owner | API `400 Bad Request` | `400` (`break periods cannot overlap`) | `400` | Not persisted | **PASS** |
| `SCHED-08` | Doctor Scheduling | Delete Tuesday shift only after `ConfirmDialog` | Org Owner | Dialog → `200` → removed & soft-deleted | `200`, removed from UI | `200` | `deleted_at` timestamp set | **PASS** |
| `PAT-01` | Patient Workflow | Multi-org login → Org selector → Branch A1 doctor filter | Patient | `/select-organization` → `/patient`; only Branch A1 doctor listed | Only `Dr. Alpha One` listed | `200` | `doctor_branches` scoped | **PASS** |
| `AVAIL-01` | Availability | Past date empty-state reason | Patient | `0` slots + past date explanation | Past date reason displayed | `200` | — | **PASS** |
| `AVAIL-02` | Availability | Holiday date empty-state reason | Patient | `"Clinic is closed for a holiday."` | Exact message displayed | `200` | `schedule_exceptions` | **PASS** |
| `AVAIL-03` | Availability | Doctor leave empty-state reason | Patient | `"Doctor is on leave."` | Exact message displayed | `200` | `schedule_exceptions` | **PASS** |
| `AVAIL-04` | Availability | Doctor not assigned to branch | Public / Patient | `"Doctor does not work at this branch."` | `slots=[]`, exact reason | `200` | `doctor_branches` | **PASS** |
| `AVAIL-05` | Availability | Normal day multi-shift + break exclusion (`9` slots) | Patient | `9` slots (`10:30` break excluded) | `9` slots loaded & rendered | `200` | — | **PASS** |
| `PAT-02` | Patient Workflow | Book `09:00` slot, reload persistence, duplicate rejected | Patient | `201`, persists on reload, re-book `409` | Booked `id=14`, persisted, re-book `409` | `201 / 409` | `appointments id=14 confirmed` | **PASS** |
| `AVAIL-06` | Availability | Fully booked day explanation | Patient | `"All slots are booked."` | Exact message displayed | `200` | `2/2` Wednesday slots booked | **PASS** |
| `QUEUE-01` | Queue Lifecycle | Check-in → Token → Dup blocked → Start → Complete → Patient view → Unauth `403` | Receptionist / Doctor / Patient | `T-1`, dup rejected, `completed`, unauth `403` | `Token #1`, `dup=400`, `completed`, `unauth=403` | `201 / 400 / 200` | `appt=completed, queue=completed` | **PASS** |
| `SEC-01` | Multi-Tenant Security | Cross-org isolation, schedule tamper, org switch, URL guard | Owner / Patient | Org A isolated; switch clears UI; URL guard | `crossDel=404`, `spoof=403`, UI cleared | `404 / 403` | Org-scoped RLS | **PASS** |
| `REL-01` | Concurrency | Two patients book same slot simultaneously | Patient 1 & 2 | One `201`, one `409`, `1` DB row | `[201, 409]`, `1` DB row | `201 / 409` | `count=1` | **PASS** |
| `REL-02` | Reliability | Double-click `Book selected slot` button | Patient | Button disables; `1` `POST` sent | `POST count=1` | `201` | `1` appointment created | **PASS** |
| `REL-03` | Reliability | Network failure during booking | Patient | Error toast, button recovers | `"Booking failed"` shown | Aborted | No orphan row | **PASS** |
| `REL-04` | Reliability | Expired/invalid JWT session | Patient | Redirect to `/login` on `401` | Redirected to `/login` | `401` | — | **PASS** |

---

## 3. Captured Visual Evidence

- [org_schedules_calendar.png](file:///c:/CLG_Projects/go_lang_appointment_management_system/frontend/e2e/screenshots/org_schedules_calendar.png) — Weekly Mon–Sun calendar showing Monday split shifts (`09:00–12:00` with `10:30-11:00` break + `13:00–15:00`) and Tuesday shift prior to confirmed deletion.
- [patient_slots_loaded.png](file:///c:/CLG_Projects/go_lang_appointment_management_system/frontend/e2e/screenshots/patient_slots_loaded.png) — Patient Care Portal showing 9 live available slots for Branch A1 + Dr. Alpha One with the break window excluded.
