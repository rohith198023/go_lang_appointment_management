# Doctor Scheduling & Queue Lifecycle Test Report — CareQueue

**Date:** 2026-12-01  
**Targets:** [OrgSchedulesPage.tsx](file:///c:/CLG_Projects/go_lang_appointment_management_system/frontend/src/pages/org/OrgSchedulesPage.tsx), [FrontDeskPage.tsx](file:///c:/CLG_Projects/go_lang_appointment_management_system/frontend/src/pages/desk/FrontDeskPage.tsx), [DoctorWorkspacePage.tsx](file:///c:/CLG_Projects/go_lang_appointment_management_system/frontend/src/pages/doctor/DoctorWorkspacePage.tsx)  
**Test Spec:** [acceptance.spec.ts](file:///c:/CLG_Projects/go_lang_appointment_management_system/frontend/e2e/acceptance.spec.ts) (`3. Doctor Scheduling Workflow` + `5. Receptionist & Doctor Lifecycle`)

---

## 1. Doctor Scheduling Scenarios

| ID | Scenario | Role | Expected Result | Actual Result | HTTP Status & API | DB Verification | Status |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| `SCHED-01` | Create Monday shift (`09:00–12:00`, `30m`, break `10:30–11:00`) | Org Owner | `201`, shown under Monday | `201`, rendered under Monday | `201` (`id=55`) | `doctor_schedules id=55` | **PASS** |
| `SCHED-02` | Create second non-overlapping Monday shift (`13:00–15:00`) | Org Owner | `201`, both Monday shifts visible | `201`, both rendered under Monday | `201` | `2` active Monday rows | **PASS** |
| `SCHED-03` | Attempt exact duplicate Monday shift (`09:00–12:00`) | Org Owner | `409 Conflict` + modal error banner | Rejected with overlap error | `409` (`overlaps with existing shift 09:00-12:00`) | No duplicate row | **PASS** |
| `SCHED-04` | Attempt overlapping Monday shift (`11:00–14:00`) | Org Owner | `409 Conflict` + modal error banner | Rejected with overlap error | `409` (`overlaps with existing shift 09:00-12:00`) | No overlapping row | **PASS** |
| `SCHED-05` | Attempt invalid time range (`15:00–13:00`) | Org Owner | UI validation blocks; API returns `400` | `"End time must be after start time."`; API `400` | `400` | Not persisted | **PASS** |
| `SCHED-06` | Attempt break outside shift (`08:00–09:30` on `16:00–18:00`) | Org Owner | UI validation blocks; API returns `400` | `"Break must fall within the shift window."`; API `400` | `400` | Not persisted | **PASS** |
| `SCHED-07` | Attempt overlapping breaks (`12:00–13:00` & `12:30–13:30`) | Org Owner | API returns `400 Bad Request` | `400` (`break periods cannot overlap`) | `400` | Not persisted | **PASS** |
| `SCHED-08` | Create Tuesday shift (`10:00–11:00`) & delete via `ConfirmDialog` | Org Owner | `ConfirmDialog` shown → `DELETE` `200` → removed & soft-deleted | Removed from UI; `deleted_at` populated | `200` | `deleted_at` set on row | **PASS** |

- **Screenshot Evidence:** [org_schedules_calendar.png](file:///c:/CLG_Projects/go_lang_appointment_management_system/frontend/e2e/screenshots/org_schedules_calendar.png)

---

## 2. Receptionist Check-In & Doctor Consultation Lifecycle

| ID | Scenario | Role | Expected Result | Actual Result | HTTP Status | DB Verification | Status |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| `QUEUE-01` | Receptionist checks in confirmed appointment → `Token #1` generated → Duplicate check-in rejected → Doctor starts & completes consultation → Patient sees `completed` → Unauthorized patient blocked (`403`) | Receptionist / Doctor / Patient | Check-in `201`, dup check-in `400/409`, start `200`, complete `200`, patient UI shows `completed`, patient queue actions `403` | `Token #1`, `dupCheckIn=400`, `start=200`, `complete=200`, patient UI showed `completed`, patient check-in & call-next returned `403` | `201 / 400 / 200 / 200 / 403` | `appointments.status='completed'`, `queue_entries.status='completed'`, `token_number=1` | **PASS** |
