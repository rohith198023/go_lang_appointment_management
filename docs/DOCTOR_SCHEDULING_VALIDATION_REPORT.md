# Doctor Scheduling Validation Report — CareQueue

**Date:** 2026-12-01  
**Targets:** [scheduling.go](file:///c:/CLG_Projects/go_lang_appointment_management_system/internal/services/scheduling.go), [clinical.go](file:///c:/CLG_Projects/go_lang_appointment_management_system/internal/handlers/clinical.go), [OrgSchedulesPage.tsx](file:///c:/CLG_Projects/go_lang_appointment_management_system/frontend/src/pages/org/OrgSchedulesPage.tsx)

---

## 1. Verified Scheduling Scenarios

| ID | Scenario | Expected | Actual | HTTP / DB Evidence | Status |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `SCHED-01` | Create Monday shift (`09:00–12:00`, `30m`, break `10:30–11:00`) | `201`, rendered under Monday | `201`, persisted in `doctor_schedules` | `201`, `id=55` | **PASS** |
| `SCHED-02` | Create second non-overlapping Monday shift (`13:00–15:00`) | `201`, both Monday shifts visible | `201`, both rendered | `201`, `2` active Monday rows | **PASS** |
| `HARD-01` | Update Monday shift (`13:00–15:00` → `13:00–16:00`) via UI & add 3rd shift (`17:00–19:00`) | `PUT /schedules/:id` → `200`; `POST` → `201`; 3 Monday shifts visible | `PUT 200`, `POST 201`, 3 shifts rendered | `200 / 201` | **PASS** |
| `SCHED-03` | Exact duplicate Monday shift (`09:00–12:00`) | `409 Conflict` + error banner | Rejected with overlap error | `409` | **PASS** |
| `SCHED-04` | Overlapping Monday shift (`11:00–14:00`) | `409 Conflict` + error banner | Rejected with overlap error | `409` | **PASS** |
| `SCHED-05` | Invalid time range (`15:00–13:00`) | Client validation blocks; API `400` | Banner shown; API `400` | `400` | **PASS** |
| `SCHED-06` | Break outside shift (`08:00–09:30` on `16:00–18:00`) | Client validation blocks; API `400` | Banner shown; API `400` | `400` | **PASS** |
| `SCHED-07` | Overlapping breaks (`12:00–13:00` & `12:30–13:30`) | API `400 Bad Request` | Rejected (`break periods cannot overlap`) | `400` | **PASS** |
| `SCHED-08` | Delete Tuesday shift only after `ConfirmDialog` | `ConfirmDialog` → `DELETE 200` → soft-deleted | Removed from UI; `deleted_at` set | `200`, `deleted_at` non-null | **PASS** |

---

## 2. Findings Fixed

- **Severity:** Medium — Schedule editing (`PUT /api/v1/org/schedules/:scheduleId`) and UI edit button were missing. Added `validateScheduleWindow` + `ValidateAndUpdateSchedule` in [scheduling.go](file:///c:/CLG_Projects/go_lang_appointment_management_system/internal/services/scheduling.go), `UpdateDoctorSchedule` in [clinical.go](file:///c:/CLG_Projects/go_lang_appointment_management_system/internal/handlers/clinical.go), route in [routes.go](file:///c:/CLG_Projects/go_lang_appointment_management_system/internal/routes/routes.go), and Edit modal in [OrgSchedulesPage.tsx](file:///c:/CLG_Projects/go_lang_appointment_management_system/frontend/src/pages/org/OrgSchedulesPage.tsx). Proved by `HARD-01` (`PASS`).
- **Existing Appointments Safety:** Updating or deleting a `doctor_schedule` row does not mutate or cancel existing `appointments` rows; confirmed appointments remain persisted and protected by `no_overlapping_doctor_appointments`.
