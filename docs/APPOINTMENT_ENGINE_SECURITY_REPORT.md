# Appointment Engine & Security Report — CareQueue

**Date:** 2026-12-01  
**Targets:** [appointments.go](file:///c:/CLG_Projects/go_lang_appointment_management_system/internal/services/appointments.go), [scheduling.go](file:///c:/CLG_Projects/go_lang_appointment_management_system/internal/services/scheduling.go), [db.go](file:///c:/CLG_Projects/go_lang_appointment_management_system/internal/database/db.go)

---

## 1. Verified Appointment Engine Invariants

1. **No Double Booking & Transaction Safety:** `bookAppointmentTx` acquires a `FOR UPDATE` row lock on `org_doctors` inside `database.WithTenantTx`, re-computes `CalculateAvailableSlots`, and relies on PostgreSQL's `EXCLUDE USING gist (doctor_id WITH =, tstzrange(start_at, end_at) WITH &&) WHERE (deleted_at IS NULL AND status NOT IN ('cancelled', 'rescheduled', 'no_show'))` (`no_overlapping_doctor_appointments`).
   - **Verified by:** `REL-01` (`[201, 409]`, `count=1` in DB) and `TestAppointmentWorkflowRepairAndE2E` (5-way concurrent race → `1` `201`, `4` `409`).
2. **Idempotency-Key Support:** `BookAppointment` reads `Idempotency-Key` header and `bookAppointmentTx` returns the existing `Appointment` if `(organization_id, idempotency_key)` matches. Frontend now generates a per-submission UUID in [PatientWorkspacePage.tsx](file:///c:/CLG_Projects/go_lang_appointment_management_system/frontend/src/pages/patient/PatientWorkspacePage.tsx) and [FrontDeskPage.tsx](file:///c:/CLG_Projects/go_lang_appointment_management_system/frontend/src/pages/desk/FrontDeskPage.tsx).
   - **Verified by:** `HARD-02` (`id1=41, id2=41`, `201 / 201`).
3. **Patient IDOR Prevention:** When `actorRole == models.RolePatient`, [clinical.go](file:///c:/CLG_Projects/go_lang_appointment_management_system/internal/handlers/clinical.go) ignores `body.PatientID` and resolves `OrgPatient` from `(organization_id, user_id)`.
4. **Booking & Cancellation Cutoffs:** `CalculateAvailableSlotsWithReason` excludes slots within `org.BookingCutoffMinutes`; `transitionAppointmentTx` enforces `org.CancelCutoffMinutes` for patients (`ErrCutoffPassed`).
5. **Rescheduling Atomicity:** `RescheduleAppointment` transitions the old appointment to `rescheduled` and creates the new appointment inside a single `WithTenantTx` transaction, rolling back both if the new slot is unavailable.
6. **Past-Date Enforcement:** Fixed in [scheduling.go](file:///c:/CLG_Projects/go_lang_appointment_management_system/internal/services/scheduling.go) (`targetDate.Before(todayMidnight)`), proved by `AVAIL-01`.
