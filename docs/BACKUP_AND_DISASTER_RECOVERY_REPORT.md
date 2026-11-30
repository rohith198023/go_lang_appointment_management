# Backup and Disaster Recovery Report — CareQueue

**Date:** 2026-12-01  
**Scope:** PostgreSQL 17 multi-tenant database backup, restore, RLS preservation, and outbox worker recovery.

---

## 1. Recovery Objectives

| Metric | Target | Mechanism |
| :--- | :--- | :--- |
| **RPO (Recovery Point Objective)** | `<= 15 minutes` | Managed PostgreSQL WAL archiving / Point-in-Time Recovery (PITR) + daily `pg_dump -Fc` snapshots |
| **RTO (Recovery Time Objective)** | `<= 30 minutes` | Automated container redeploy + `pg_restore` / PITR replay |

---

## 2. Backup Scope & Security Requirements

A full CareQueue backup MUST include:
1. All global tables (`users`, `user_sessions`, `otp_challenges`, `organizations`, `audit_logs`, `schema_migrations`).
2. All 13 RLS-protected tenant tables (`branches`, `departments`, `organization_memberships`, `org_doctors`, `org_patients`, `doctor_schedules`, `schedule_breaks`, `schedule_exceptions`, `appointments`, `appointment_histories`, `queue_entries`, `notifications`, `outbox_events`).
3. PostgreSQL extensions (`btree_gist` for double-booking exclusion constraints).
4. `FORCE ROW LEVEL SECURITY` policies, GIST constraints, and `SECURITY DEFINER` functions (`carequeue_claim_outbox_events`, `carequeue_platform_appointment_count`).
5. Non-superuser runtime role (`carequeue_app` with `NOSUPERUSER NOBYPASSRLS`) via `pg_dumpall --roles-only` or `deploy/postgres-init/01-app-role.sql`.

### Backup Commands
```bash
# 1. Custom-format dump (preserves schemas, constraints, RLS policies, and SECURITY DEFINER functions)
pg_dump -Fc -U postgres -h "$PGHOST" -d healthcare_db -f "carequeue_$(date -u +%F_%H%M).dump"

# 2. Encrypt before off-site upload
gpg --symmetric --cipher-algo AES256 "carequeue_$(date -u +%F_%H%M).dump"
```

---

## 3. Restore & Verification Procedure

```bash
# 1. Provision target database and non-superuser role
createdb -U postgres -h "$PGHOST" healthcare_db_restored
psql -U postgres -h "$PGHOST" -d healthcare_db_restored -f deploy/postgres-init/01-app-role.sql

# 2. Restore custom-format dump
pg_restore -U postgres -h "$PGHOST" -d healthcare_db_restored --no-owner --role=postgres carequeue_backup.dump

# 3. Re-grant runtime privileges & verify RLS + GIST constraints
psql -U postgres -h "$PGHOST" -d healthcare_db_restored -c "
  SELECT relname, relrowsecurity, relforcerowsecurity
  FROM pg_class
  WHERE relname IN (
    'branches','departments','organization_memberships','org_doctors','org_patients',
    'doctor_schedules','schedule_breaks','schedule_exceptions','appointments',
    'appointment_histories','queue_entries','notifications','outbox_events'
  )
  ORDER BY relname;
"
```

---

## 4. Outbox Worker Restart & Dead-Letter Recovery

- **Crash Recovery:** `carequeue_claim_outbox_events` atomically sets `status = 'processing'` and `next_retry_at = NOW() + interval '5 minutes'` using `FOR UPDATE SKIP LOCKED`. If the worker process crashes mid-SMTP-delivery, any stale `processing` row whose `next_retry_at <= NOW()` is automatically reclaimed on worker restart (verified in `TestStrictPostgreSQLTenantIsolation/OutboxWorkerAndRecovery`).
- **Retry & Dead-Lettering:** Failed deliveries increment `attempts` and set exponential backoff (`2^attempts * 5s`) with `status = 'pending'`. Once `attempts >= max_attempts` (default 5), the row transitions to `status = 'dead_letter'` and increments `carequeue_outbox_dead_letter_total` (verified in `TestStrictPostgreSQLTenantIsolation/OutboxWorkerAndRecovery`).

---

## 5. Verification Status

| Check | Status | Notes |
| :--- | :--- | :--- |
| Outbox crash recovery (`processing` -> `delivered`) | **VERIFIED (Automated Test)** | Tested in `internal/security_rls_idempotency_test.go` |
| Outbox dead-letter transition (`max_attempts` reached) | **VERIFIED (Automated Test)** | Tested against unreachable SMTP port in `internal/security_rls_idempotency_test.go` |
| Live `pg_dump` / `pg_restore` drill | **INFRASTRUCTURE-DEPENDENT** | Documented in `docs/DISASTER_RECOVERY_RUNBOOK.md`; requires production/staging PostgreSQL operator execution prior to go-live |
| Live external SMTP delivery | **NOT TESTED LIVE** | `SMTP_HOST`/`SMTP_USER`/`SMTP_PASS` are unset in local `.env` |
