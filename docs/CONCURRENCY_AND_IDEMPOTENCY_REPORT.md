# Concurrency & Idempotency Report — CareQueue

**Date:** 2026-12-01  
**Scope:** Concurrent booking, rescheduling, cancellation, idempotency-key replay, payload mismatch protection, transaction rollback, queue token generation, and consultation transitions.

---

## 1. Vulnerabilities Identified & Remediated

### 1.1 Idempotency-Key Payload Mismatch (`internal/services/appointments.go`)
- **Finding:** `bookAppointmentTx` previously checked only `WHERE organization_id = ? AND idempotency_key = ?` and returned the existing appointment without verifying that the request payload or actor matched. An unrelated request reusing an existing `Idempotency-Key` could receive another patient's/slot's appointment.
- **Remediation:**
  - Added `IdempotencyHash` (SHA-256 of `orgID | actorUserID | BranchID | DepartmentID | DoctorID | PatientID | StartAt.UTC() | Notes`) on `models.Appointment`.
  - Mismatched replays now return `ErrIdempotencyConflict` (`409 Conflict`).
  - Added `errIdempotencyRace` handling in `BookAppointment` so concurrent identical `Idempotency-Key` requests that hit `idx_appt_org_idempotency` roll back cleanly and return the winning appointment (or `ErrIdempotencyConflict` if payloads differ).

### 1.2 Lock Ordering Inversion in Queue vs. Appointment Transitions (`internal/services/queue.go`)
- **Finding:** `TransitionAppointment` locked `appointments` (`FOR UPDATE`) and then updated `queue_entries`, whereas `StartConsultation`, `CompleteConsultation`, and `UpdateQueueStatus` locked `queue_entries` (`FOR UPDATE`) first and then updated `appointments`—creating an AB-BA deadlock risk and allowing a concurrent cancellation to be overwritten.
- **Remediation:** `StartConsultation`, `CompleteConsultation`, and `UpdateQueueStatus` now lock `appointments` (`FOR UPDATE`) **before** locking `queue_entries` (`FOR UPDATE`), and all three enforce `CanTransition` / queue-status guards (`StartConsultation` checks `ApptInConsultation`, `CompleteConsultation` checks `ApptCompleted`, and `UpdateQueueStatus` restricts transitions to `QueueWaiting`/`QueueCalled` and checks `ApptNoShow`).

---

## 2. Concurrency & State Machine Controls Verified

| Control | Mechanism | Verification |
| :--- | :--- | :--- |
| **Double-booking prevention** | `OrgDoctor` `FOR UPDATE` lock + PostgreSQL `no_overlapping_doctor_appointments` GIST exclusion constraint | `TestMultiTenantHealthcareWorkflows`, `TestAppointmentWorkflowRepairAndE2E` |
| **Idempotency replay & mismatch rejection** | `idx_appt_org_idempotency` unique index + `IdempotencyHash` SHA-256 verification | `TestIdempotencyAndConcurrencyHardening` |
| **Concurrent idempotency race** | `errIdempotencyRace` rollback & re-read | `TestIdempotencyAndConcurrencyHardening` |
| **Reschedule rollback** | `RescheduleAppointment` wraps `ApptRescheduled` + `bookAppointmentTx` in one `WithTenantTx` | `TestIdempotencyAndConcurrencyHardening` |
| **Simultaneous check-in & token generation** | `Appointment` `FOR UPDATE` + `OrgDoctor` `FOR UPDATE` + `uq_queue_daily_token` unique index | `TestIdempotencyAndConcurrencyHardening`, `TestMultiTenantHealthcareWorkflows` |
| **Status transition state machine** | `allowedTransitions` map + RBAC + cancellation cutoff + `StartConsultation`/`CompleteConsultation`/`UpdateQueueStatus` guards | `TestAppointmentWorkflowRepairAndE2E`, `TestIdempotencyAndConcurrencyHardening` |
| **Simultaneous consultation transitions** | `Appointment` `FOR UPDATE` + `QueueEntry` `FOR UPDATE` + `CanTransition` | `TestIdempotencyAndConcurrencyHardening` |
