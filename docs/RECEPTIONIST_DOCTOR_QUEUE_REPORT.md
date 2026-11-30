# Receptionist & Doctor Queue Lifecycle Report — CareQueue

**Date:** 2026-12-01  
**Targets:** [queue.go](file:///c:/CLG_Projects/go_lang_appointment_management_system/internal/services/queue.go), [FrontDeskPage.tsx](file:///c:/CLG_Projects/go_lang_appointment_management_system/frontend/src/pages/desk/FrontDeskPage.tsx), [DoctorWorkspacePage.tsx](file:///c:/CLG_Projects/go_lang_appointment_management_system/frontend/src/pages/doctor/DoctorWorkspacePage.tsx)

---

## 1. Verified Queue & Consultation Scenarios

| ID | Scenario | Expected | Actual | HTTP / DB Evidence | Status |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `QUEUE-01` | Receptionist check-in → Token `#1` → Dup check-in rejected → Doctor Start → Doctor Complete → Patient sees `completed` → Unauthorized patient blocked | Token generated, dup check-in rejected (`400`), status `completed` in DB & UI, patient queue endpoints `403` | `Token #1`, `dupCheckIn=400`, `start=200`, `complete=200`, patient UI showed `completed`, patient check-in/call-next returned `403` | `201 / 400 / 200 / 200 / 403`, `appt_status=completed`, `queue_status=completed` | **PASS** |
| `HARD-04` | Walk-in patient registration on `/desk` → Walk-in booking → Check-in → Skip patient | Walk-in patient & appointment created, checked in, skipped in UI & DB | `pat=201`, `checkIn=201`, `skip=200` | `queue_entries status=skipped` | **PASS** |

---

## 2. Queue Invariants & Corrections

- **Daily Token Serialization:** `CheckInAppointment` locks the `OrgDoctor` row (`FOR UPDATE`) inside `WithTenantTx` and computes `COALESCE(MAX(token_number), 0) + 1` per `(organization_id, branch_id, doctor_id, queue_date)`, backed by `uq_queue_daily_token`.
- **Position Recalculation:** `recalculateWaitingPositions` re-indexes `waiting` entries (`1..N`) on `CallNextPatient`, `StartConsultation`, `CompleteConsultation`, and `UpdateQueueStatus` (`skipped` / `no_show`).
- **Correction Applied:** `StartConsultation` and `CompleteConsultation` previously hardcoded `FromStatus` in `AppointmentHistory` (`queue.go:213, 255`); updated to read the appointment's actual `Status` before updating.
- **Remaining Limitation:** `UpdateQueueStatus` supports `skipped` and `no_show` transitions; re-queuing a `skipped` patient back to `waiting` is not implemented as a dedicated endpoint (requires booking/check-in or direct admin transition).
