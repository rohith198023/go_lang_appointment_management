# Staging Test Results — CareQueue

**Date:** 2026-11-30  
**Environment:** Compiled `carequeue-api.exe` (`:5678`) + Vite Proxy (`:5173`) + PostgreSQL 17 (`healthcare_db` as `carequeue_app` `NOBYPASSRLS`)  

---

## 1. Executed and Passed

| # | Scenario | Exact Command / Procedure | Expected Result | Actual Result |
| :--- | :--- | :--- | :--- | :--- |
| 1 | Health & Readiness | `GET /health/live` & `GET /health/ready` | `alive` & `ready` | `live=alive ready=ready db_conns=1` |
| 2 | Frontend Proxy | `GET http://localhost:5173` | `200 OK` | `FRONTEND_PROXY: status=200` |
| 3 | Multi-Clinic Onboarding | `POST /api/v1/organizations/register` (`Sunrise Health`, `Metro Care`) | Both created (`201`) | `ORGS_CREATED: c1=20 c2=21` |
| 4 | Cross-Tenant Access Block | Clinic 1 token + `X-Organization-ID: 21` on `/api/v1/org/patients` | `403 Forbidden` | `CROSS_TENANT_BLOCKED: status=403` |
| 5 | Schedules, Breaks & Holidays | `POST /schedules` + `POST /exceptions` (`holiday`) | 5 normal slots, 0 holiday slots | `SLOTS: normal=5 holiday=0` |
| 6 | Full Queue Lifecycle | `POST /appointments` → `/check-in` → `/call-next` → `/start` → `/complete` | Token `#1`, `completed` | `QUEUE_LIFECYCLE: token=1 final_status=completed` |
| 7 | Reschedule & Cancel | `POST /reschedule` → `POST /transition` (`cancelled`) | New appt created, then `cancelled` | `RESCHED_AND_CANCEL: resched_id=15 cancel_status=cancelled` |
| 8 | 5x Concurrent HTTP Booking | 5 parallel `POST /appointments` on same slot | 1 `201 Created`, 4 `409 Conflict` | `CONCURRENT_HTTP_5X: 201,409,409,409,409` |
| 9 | Failed SMTP + Dead-Letter | `TestFailureRecoveryAndOutbox` (`SMTPHost=127.0.0.1:1`, `MaxAttempts=2`) | Retries, then `dead_letter` | `PASS` (`outbox_dead_letter` logged) |
| 10 | Transaction Rollback | `TestFailureRecoveryAndOutbox` simulated crash inside `WithTenantTx` | 0 partial rows committed | `PASS` (`afterCount == beforeCount`) |
| 11 | DB Unavailable Readiness | `TestFailureRecoveryAndOutbox` closed `sqlDB` → `GET /health/ready` | `503 Service Unavailable` | `PASS` (`status=503`) |
| 12 | Full Go Integration Suite | `go test -count=1 -v ./internal/...` | All 4 suites pass | `PASS ok project/internal 9.139s` |
| 13 | Backup & Restore | `pg_dump -Fc` + `pg_restore` into `healthcare_db_restore_test` | 13 `FORCE RLS` tables + GIST constraint | `BACKUP_MS=386 RESTORE_MS=1938`, `force_rls_tables=13 gist_constraint=1` |
| 14 | Frontend Typecheck, Lint, Build | `npx tsc --noEmit && npm run lint && npm run build` | 0 errors | `tsc` 0 errors, `oxlint` 0 errors (20 warnings), Vite built in `1.03s` |

---

## 2. Executed and Failed
*None.* (All executed tests passed after fixes.)

---

## 3. Blocked by Environment

| # | Scenario | Exact Blocker | Exact Commands to Run Once Unblocked |
| :--- | :--- | :--- | :--- |
| 1 | Docker Compose Full Stack (`postgres`, `backend`, `frontend`/Nginx) | Docker Desktop Linux engine pipe (`//./pipe/dockerDesktopLinuxEngine`) is not running on this Windows host. | `docker compose build --no-cache && docker compose up -d && docker compose ps` |
| 2 | Linux `go test -race ./...` & GitHub Actions CI | Local MinGW `cc1.exe` is 32-bit (`64-bit mode not compiled in`), and `gh` CLI is not installed / repo not pushed to trigger remote CI. | Push to GitHub to run `.github/workflows/ci.yml` on `ubuntu-latest` (or run `go test -race -v ./internal/...` inside a 64-bit Linux container). |

---

## 4. Not Yet Tested
- **Container Restart with Persistent Volume:** Dependent on Docker Desktop daemon running (`docker compose restart postgres backend && docker compose ps`).
- **PostgreSQL OS Service Restart Mid-Traffic:** Not executed (requires elevated Windows service privileges).
- **Live External SMTP Delivery:** Tested failure/retry/dead-letter path; live external SMTP delivery requires staging SMTP credentials in `.env`.
