# CareQueue Production Deployment Guide

This guide covers building, running, operating, and troubleshooting the containerized CareQueue stack (`postgres`, `backend`, and `frontend` Nginx) with Docker Compose, as well as connecting to an external managed PostgreSQL/Supabase instance.

---

## 1. Prerequisites

- **Docker Engine** `24+` and **Docker Compose** `v2.20+`
- **Ports available on host:** `8080` (frontend Nginx) and `5678` (backend API, optional if only proxied via Nginx)
- **PostgreSQL:** Either the bundled `postgres:17-alpine` container or a managed PostgreSQL 17 / Supabase database with `btree_gist` enabled and a `NOSUPERUSER NOBYPASSRLS` application role (`carequeue_app`).

> **Note on Redis:** CareQueue does not use Redis; rate limiting is handled in-memory by Fiber middleware and asynchronous notifications/retries are persisted in PostgreSQL (`outbox_events`).

---

## 2. Required Environment Variables

Copy `.env.example` to `.env` (never commit `.env` to version control) and set production values:

| Variable | Description | Example / Notes |
| :--- | :--- | :--- |
| `PORT` | Backend HTTP listen port | `:5678` |
| `CORS_ORIGINS` | Comma-separated allowed browser origins | `https://app.carequeue.example` or `http://localhost:8080` |
| `POSTGRES_PASSWORD` | Password for containerized `postgres` superuser | Strong random string |
| `DSN` | Runtime PostgreSQL DSN (`NOSUPERUSER NOBYPASSRLS` role) | `postgres://carequeue_app:<pw>@postgres:5432/healthcare_db?sslmode=disable` |
| `MIGRATE_DSN` | Migration PostgreSQL DSN (runs `AutoMigrate` & RLS setup on startup) | `postgres://postgres:<pw>@postgres:5432/healthcare_db?sslmode=disable` |
| `JWT_SECRET` | HMAC-SHA256 signing key (min 32 random bytes) | `openssl rand -hex 32` |
| `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASS`, `SMTP_FROM` | Outbox & OTP email delivery credentials | Required in staging/production |

### Using Managed Supabase Instead of Local `postgres` Container
Set `DSN` and `MIGRATE_DSN` in `.env` to your Supabase PostgreSQL 17 connection strings (`?sslmode=require`) and start only `backend` and `frontend`:
```bash
docker compose up -d --build backend frontend
```

---

## 3. Building Images

```bash
docker compose config
docker compose build --no-cache
```

- **Backend image** (`Dockerfile`): Multi-stage `golang:1.24-alpine` → `alpine:3.21`, runs as non-root `appuser`, exposes `:5678`, healthcheck hits `/health/ready`.
- **Frontend image** (`frontend/Dockerfile`): Multi-stage `node:24-alpine` (`npm run build` → `dist/`) → `nginx:1.27-alpine` using `frontend/nginx.conf` (SPA fallback + `/api/` and `/health/` reverse proxy to `http://backend:5678`).

---

## 4. Starting the Application

```bash
docker compose up -d --build
```

Verify container health and endpoints:
```bash
docker compose ps
curl -fsS http://127.0.0.1:5678/health/ready
curl -fsS http://127.0.0.1:8080/health/ready
curl -fsS http://127.0.0.1:8080/api/v1/public/organizations
```

---

## 5. Inspecting Logs

```bash
docker compose logs -f
docker compose logs -f backend
docker compose logs -f frontend
docker compose logs -f postgres
```

---

## 6. Restarting Services

```bash
docker compose restart backend
docker compose restart frontend
```

---

## 7. Stopping Services

```bash
# Stop containers while preserving pgdata volume
docker compose down
```

> Never run `docker compose down -v` in production; `-v` deletes the `pgdata` volume.

---

## 8. Database Persistence & Backups

- Containerized PostgreSQL stores data in the named volume `pgdata` (`/var/lib/postgresql/data`).
- Initial role creation (`carequeue_app` with `NOSUPERUSER NOBYPASSRLS`) is automated by `deploy/postgres-init/01-app-role.sql` on first initialization.
- Manual logical backup & restore:
  ```bash
  docker compose exec -T postgres pg_dump -U postgres -Fc healthcare_db > carequeue_backup.dump
  docker compose exec -T postgres pg_restore -U postgres -d healthcare_db --clean --if-exists < carequeue_backup.dump
  ```

---

## 9. Deploying Updates

```bash
git pull origin main
docker compose build
docker compose up -d --remove-orphans
docker compose ps
```

---

## 10. Troubleshooting Common Failures

| Symptom | Cause | Resolution |
| :--- | :--- | :--- |
| `backend` stays `unhealthy` | `MIGRATE_DSN` or `DSN` unreachable, or `carequeue_app` role missing | Check `docker compose logs backend`; ensure `01-app-role.sql` ran or create `carequeue_app` role |
| `frontend` returns `502 Bad Gateway` on `/api/` | `backend` container not yet ready or stopped | Check `docker compose ps` and `docker compose logs backend` |
| CORS errors in browser | `CORS_ORIGINS` does not include the frontend URL | Update `CORS_ORIGINS` in `.env` and `docker compose up -d backend` |
| `403` or empty data on tenant queries | `DSN` is using `postgres` superuser or `app.current_org_id` missing | Ensure `DSN` uses `carequeue_app` (`NOBYPASSRLS`) and requests pass `X-Organization-ID` |
