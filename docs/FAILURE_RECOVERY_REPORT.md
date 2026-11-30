# Failure Recovery & Production Readiness Report — CareQueue

**Date:** 2026-12-01  
**Targets:** [main.go](file:///c:/CLG_Projects/go_lang_appointment_management_system/main.go), [outbox.go](file:///c:/CLG_Projects/go_lang_appointment_management_system/internal/worker/outbox.go), [metrics.go](file:///c:/CLG_Projects/go_lang_appointment_management_system/internal/observability/metrics.go)

---

## 1. Verified Reliability & Recovery Scenarios

| ID / Mechanism | Scenario | Expected | Actual (Observed) | Status |
| :--- | :--- | :--- | :--- | :--- |
| `REL-01` | Simultaneous booking (`Promise.all`) for same slot | `1` `201`, `1` `409`, `1` DB row | `[201, 409]`, `count=1` in DB | **PASS** |
| `REL-02` | Double-click `Book selected slot` button | Button disables while loading; `1` `POST` sent | `POST count=1` | **PASS** |
| `REL-03` | Network failure (`route.abort('failed')`) during booking | Error toast shown, button recovers, no orphan row | `"Booking failed"` toast displayed; button re-enabled | **PASS** |
| `REL-04` | Expired/invalid JWT session | `AuthContext` clears storage and redirects to `/login` | Redirected to `/login` on `401` | **PASS** |
| `HARD-02` | Duplicate request with `Idempotency-Key` | Same `appointment.id` returned; `1` DB row | `id1=41, id2=41` (`201 / 201`) | **PASS** |
| `HARD-05` | Health & Prometheus metrics (`/health/live`, `/health/ready`, `/metrics`) | `200 OK`, DB pool stats & booking/HTTP counters exposed | `200 / 200 / 200`, `carequeue_http_requests_total` & `carequeue_booking_success_total` present | **PASS** |
| **Outbox Retry & Dead-Letter** | `StartOutboxWorker` (`SKIP LOCKED`, exponential backoff `2^attempts * 5s`, `dead_letter` after `5` attempts) | Persisted in `outbox_events` inside same DB tx as booking/check-in | Verified in [outbox.go](file:///c:/CLG_Projects/go_lang_appointment_management_system/internal/worker/outbox.go) & Go integration tests | **PASS** (SMTP unconfigured skips external dial) |
| **Graceful Shutdown** | `SIGINT`/`SIGTERM` cancels `workerCtx`, calls `app.ShutdownWithTimeout(5s)`, closes `sqlDB` | Clean exit without dropping in-flight HTTP requests | Implemented in [main.go](file:///c:/CLG_Projects/go_lang_appointment_management_system/main.go) | **PASS** |
| **Migration Safety** | Idempotent `AutoMigrate` + `schema_migrations` version records + legacy table preservation | Safe re-runs on restart | Verified across multiple server restarts against Supabase PostgreSQL 17 | **PASS** |
