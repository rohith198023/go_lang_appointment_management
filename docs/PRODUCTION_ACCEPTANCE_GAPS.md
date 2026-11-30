# Production Acceptance Gaps — CareQueue

**Date:** 2026-12-01  
**Assessment Scope:** Full Browser-Level Acceptance Testing + Go Backend + Supabase PostgreSQL 17

---

## 1. Defects Found & Fixed During Browser Acceptance Testing

1. **Label Accessibility (`Input` & `Select`):** [Input.tsx](file:///c:/CLG_Projects/go_lang_appointment_management_system/frontend/src/components/ui/Input.tsx) lacked a `useId()` fallback when `id`/`name` props were omitted, breaking `<label htmlFor>` linkage. **Fixed & verified.**
2. **Public Doctor Discovery Missing Branches:** `ListPublicOrgDoctors` in [clinical.go](file:///c:/CLG_Projects/go_lang_appointment_management_system/internal/handlers/clinical.go) did not preload `Branches` on `organization`, causing the Patient Portal Branch dropdown to show `No branches`. **Fixed & verified.**
3. **Patient Portal Re-select & Stale-Response Race:** Re-selecting the active organization in [PatientWorkspacePage.tsx](file:///c:/CLG_Projects/go_lang_appointment_management_system/frontend/src/pages/patient/PatientWorkspacePage.tsx) wiped `branches` without re-fetching, and concurrent `/slots` responses could overwrite newer selections. **Fixed with early-return guards & `slotReqSeq`.**
4. **Past-Date Slot Reason:** `CalculateAvailableSlotsWithReason` in [scheduling.go](file:///c:/CLG_Projects/go_lang_appointment_management_system/internal/services/scheduling.go) reported weekday-off instead of `"Cannot view or book slots for a past date."`. **Fixed & verified.**

---

## 2. Remaining Environment & Coverage Gaps (Honest Disclosure)

| Area | Status | Details & Recommendation |
| :--- | :--- | :--- |
| **Go Race Detector (`go test -race`)** | **BLOCKED locally** | Local Windows host has 32-bit MinGW `cc1.exe` (CGO `-race` requires 64-bit GCC). Configured on `ubuntu-latest` in `.github/workflows/ci.yml`. |
| **Docker Compose Stack Verification** | **BLOCKED locally** | `dockerDesktopLinuxEngine` daemon is not running on this host. |
| **Live External SMTP Delivery** | **NOT TESTED live** | Auth/OTP & outbox flows are verified up to DB persistence; real external SMTP delivery requires production SMTP credentials. |
| **Booking Cutoff & API Timeout UI Retry** | **PARTIAL** | Cutoff exclusion is verified in Go integration tests (`TestAppointmentWorkflowRepairAndE2E`); browser E2E tested network abort recovery (`REL-03`), while live `booking_cutoff_minutes` toggling via `OrgBranchesPage` was not separately scripted in Playwright. |
| **E2E Test Artifacts in Supabase** | **NOTE** | Isolated `E2E Hospital Alpha` / `E2E Clinic Beta` test organizations created during Playwright runs remain in the configured Supabase instance (no existing `Test Clinic` data was modified or deleted). |
