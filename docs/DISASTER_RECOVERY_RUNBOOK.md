# Disaster Recovery & Incident Runbook — CareQueue

## 1. Recovery Objectives
- **RPO (Recovery Point Objective):** `<= 15 minutes` (via continuous PostgreSQL WAL archiving / managed PITR + daily full `pg_dump -Fc` snapshots).
- **RTO (Recovery Time Objective):** `<= 30 minutes` (automated container redeploy + `pg_restore` / PITR replay).

## 2. Backup Procedure
```bash
# Encrypted custom-format PostgreSQL backup
pg_dump -Fc -U postgres -h localhost -d healthcare_db -f carequeue_$(date +%F_%H%M).dump
# Encrypt before off-site upload (e.g. AWS KMS / GPG)
gpg --symmetric --cipher-algo AES256 carequeue_$(date +%F_%H%M).dump
```
- **Retention:** 7 daily, 4 weekly, 12 monthly encrypted snapshots.

## 3. Restore & Verification Procedure
```bash
# 1. Create target database
createdb -U postgres -h localhost healthcare_db_restored

# 2. Restore dump
pg_restore -U postgres -h localhost -d healthcare_db_restored carequeue_backup.dump

# 3. Verify row counts & RLS policies
psql -U postgres -d healthcare_db_restored -c "SELECT COUNT(*) FROM organizations;"
psql -U postgres -d healthcare_db_restored -c "SELECT relname, relrowsecurity, relforcerowsecurity FROM pg_class WHERE relrowsecurity = true;"
```

## 4. Incident Response Playbook
1. **Service Degradation / 5xx Spike:**
   - Check `GET /health/ready` and `GET /metrics` (`carequeue_http_errors_total`, `carequeue_db_open_connections`).
   - Filter JSON `slog` logs by `request_id` and `org_id`.
2. **Database Outage:**
   - `/health/ready` returns `503 Service Unavailable`; load balancer stops routing traffic while `/health/live` keeps container diagnostics available.
3. **Tenant Security Incident / Compromised Account:**
   - Suspend tenant immediately via `PATCH /api/v1/platform/organizations/:orgId/status` (`{"status": "suspended"}`).
   - Revoke user sessions via `POST /api/v1/auth/change-password` or `UPDATE user_sessions SET revoked_at = NOW() WHERE user_id = ?`.
4. **Outbox Dead-Letter Backlog:**
   - Inspect `SELECT id, organization_id, event_type, attempts, last_error FROM outbox_events WHERE status = 'dead_letter';`
   - Once SMTP/downstream is healthy, reset `status = 'pending', attempts = 0, next_retry_at = NOW()` to replay safely.
