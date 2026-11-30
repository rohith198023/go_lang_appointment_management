# Multi-Tenant Browser & API Security Report — CareQueue

**Date:** 2026-12-01  
**Organizations Tested:** Isolated `E2E Hospital Alpha` (`Org A`) vs. `E2E Clinic Beta` (`Org B`)  
**Test Spec:** [acceptance.spec.ts](file:///c:/CLG_Projects/go_lang_appointment_management_system/frontend/e2e/acceptance.spec.ts) (`6. Multi-Tenant Browser & API Isolation` + `7. Reliability`)

---

## 1. Executed Security & Isolation Scenarios

| ID | Scenario | Role | Expected Result | Actual Result | HTTP Status | Status |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| `SEC-01a` | Org A Owner queries `/org/patients` | Org A Owner | Org B's `Patient Beta` is never returned | `Patient Beta` absent from JSON response | `200` | **PASS** |
| `SEC-01b` | Org A Owner queries `/org/appointments` | Org A Owner | Org B's `"Secret Org B visit"` is never returned | Org B appointment absent from JSON response | `200` | **PASS** |
| `SEC-01c` | Org A Owner attempts `DELETE /org/schedules/:orgBScheduleId` | Org A Owner | Rejected (`403` or `404`), Org B schedule intact | Returned `404 Not Found` (tenant-scoped query) | `404` | **PASS** |
| `SEC-01d` | Org A Owner spoofs `X-Organization-ID: <Org B ID>` | Org A Owner | Rejected with `403 Forbidden` | Returned `403 Forbidden` | `403` | **PASS** |
| `SEC-01e` | Multi-org Patient switches from Org A to Org B in browser | Patient | Stale Org A appointments cleared immediately | Zero `Dr. Alpha One` rows rendered after switch | `200` | **PASS** |
| `SEC-01f` | Patient navigates directly to `/org/schedules` and `/desk` | Patient | `ProtectedRoute` redirects back to `/patient` | Both direct URLs redirected to `/patient` | — | **PASS** |
| `QUEUE-01` | Patient attempts `/org/appointments/:id/check-in` and `/org/queues/call-next` | Patient | `RequireTenantRole` rejects with `403 Forbidden` | Both endpoints returned `403 Forbidden` | `403` | **PASS** |
| `REL-01` | Two patients simultaneously book the same slot (`Promise.all`) | Patient 1 & 2 | Exactly one `201 Created`, one `409 Conflict`, `1` DB row | `[201, 409]`, PostgreSQL `count=1` | `201 / 409` | **PASS** |
| `REL-04` | Expired/invalid JWT token in `localStorage` | Patient | `AuthContext` clears storage and redirects to `/login` | Redirected to `/login` | `401` | **PASS** |
