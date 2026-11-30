# Remaining Production Blockers & Limitations — CareQueue

**Date:** 2026-12-01  

---

## 1. Environment & Infrastructure Blockers

| # | Blocker / Gap | Impact | Status | Required Action Before Production Cutover |
| :--- | :--- | :--- | :--- | :--- |
| 1 | **`go test -race` blocked on local Windows** | Go race detector requires 64-bit CGO GCC (`cc1.exe` on host is 32-bit MinGW). | **BLOCKED locally** | Run `go test -race ./...` in 64-bit Linux CI (already configured on `ubuntu-latest` in `.github/workflows/ci.yml`). |
| 2 | **Docker Compose full-stack boot** | `dockerDesktopLinuxEngine` daemon is offline on this Windows host. | **BLOCKED locally** | Verify `docker compose up --build` in CI/staging Linux host. |
| 3 | **External SMTP Delivery** | `SMTP_HOST`/`SMTP_USER`/`SMTP_PASS` are unset in local `.env`; `deliverEvent` marks outbox events delivered after persisting in-app notifications. | **NOT TESTED live** | Configure production SMTP credentials and verify external email delivery & dead-letter alerting. |
| 4 | **Database Backup & PITR Runbook** | Supabase / PostgreSQL automated backups and restore drills are managed at the infrastructure layer, not scripted inside this repo. | **INFRASTRUCTURE** | Enable automated daily snapshots + PITR on production PostgreSQL and execute a restore drill. |
| 5 | **Skipped Patient Re-Queue Endpoint** | `UpdateQueueStatus` supports `skipped` and `no_show`; there is no dedicated `POST /queues/:queueId/requeue` endpoint to move a `skipped` entry back to `waiting`. | **LOW** | Add `requeue` transition if front-desk staff need one-click recovery for skipped patients. |
