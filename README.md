# FieldServicePro

A full-stack Field Service Management platform for dispatching technicians, tracking work orders, maintaining equipment histories, and managing service parts inventory.

**Stack:** React 19 (JavaScript, Vite, React Router) · Go 1.24 REST API · PostgreSQL 16 · Docker Compose

## Features

| Area | What it does |
| --- | --- |
| Authentication & roles | Email/password login with PBKDF2-SHA256 hashing and signed bearer tokens. Three roles: **Administrator**, **Dispatcher**, **Technician**. Authorization is enforced in the service layer, not just the UI. |
| Customers & sites | Customers with one or more service locations, searchable and paginated. |
| Equipment | Registration per site (serial number, manufacturer, model, install date) with a maintenance history of every work order performed on the unit. |
| Work orders | Create, assign, schedule, start/pause, complete, and cancel. Priorities, deadlines, overdue flags, and an append-only job history. |
| Technician view | Technicians see only their own jobs, can start and pause them, record parts used, and complete them with a service report. |
| Parts inventory | Stock levels, reorder points, low-stock flags, restocks and corrections with a reason, and usage recorded against work orders. Stock changes are transactional and cannot go negative. |
| Service reports | Findings, actions, and time spent, saved atomically with job completion. |
| Dashboards | Admin/dispatcher statistics (open, overdue, unassigned, completed, low stock) and per-technician workload. Technicians see their own counts. |
| Lists | Search, status and priority filters, and pagination with validated query parameters. |
| Validation & errors | Field-level validation errors (HTTP 422), 409 for invalid state transitions and insufficient stock, and consistent JSON error bodies. |

## Quick start (Docker)

```bash
cp .env.example .env          # then edit POSTGRES_PASSWORD and JWT_SECRET
docker compose up --build
```

Open **http://localhost:8081**. The API is served under `/api/v1` through the frontend's nginx proxy.

Demo data loads on first start when `SEED_DEMO=true`. Demo accounts (password `Demo12345!`):

| Role | Email |
| --- | --- |
| Administrator | `admin@fieldservicepro.local` |
| Dispatcher | `dispatcher@fieldservicepro.local` |
| Technician | `sam@fieldservicepro.local`, `priya@fieldservicepro.local`, `leo@fieldservicepro.local` |

> The demo password is public in this repository. Change it or set `SEED_DEMO=false` before deploying anywhere other than a local machine.

## Running the tests

Backend (Go standard library tests plus `httptest` API tests, using the in-memory store):

```bash
cd backend
go test ./...
go test -race ./internal/service/
go vet ./...
```

Frontend (Node's built-in test runner for the pure logic modules):

```bash
cd frontend
npm install
npm test
npm run build
```

## Local development without Docker

1. Start PostgreSQL 16 and create a database.
2. Backend: `cd backend && DATABASE_URL=postgres://... JWT_SECRET=<16+ chars> SEED_DEMO=true go run ./cmd/server`
   (or `STORE_DRIVER=memory` to run without PostgreSQL; data is then not persisted).
3. Frontend: `cd frontend && npm install && npm run dev` (Vite proxies `/api` to `http://localhost:8080`).

## Configuration

| Variable | Default | Purpose |
| --- | --- | --- |
| `STORE_DRIVER` | `postgres` | `postgres` or `memory` |
| `DATABASE_URL` | — | PostgreSQL connection string (required for `postgres`) |
| `JWT_SECRET` | — | Token signing secret, at least 16 characters (required) |
| `JWT_TTL` | `8h` | Token lifetime |
| `SEED_DEMO` | `false` | Load demo data on first start |
| `HTTP_ADDR` | `:8080` | Listen address |
| `POSTGRES_*`, `APP_PORT` | see `.env.example` | Docker Compose settings |

## Project layout

```
backend/
  cmd/server/            entry point, wiring, graceful shutdown
  internal/config/       environment configuration
  internal/domain/       entities, workflow rules, validation, sentinel errors
  internal/auth/         password hashing and token signing
  internal/service/      use cases and authorization; repository interfaces
  internal/store/postgres/  PostgreSQL repositories, transactions, migrations
  internal/store/memory/    in-memory repositories (tests and quick runs)
  internal/api/          HTTP routing, handlers, JSON responses
  internal/seed/         idempotent demo data
frontend/
  src/api/               REST client
  src/auth/              session context
  src/lib/               formatting, workflow rules, async hook (with tests)
  src/components/        layout and shared UI
  src/pages/             screens for each feature
database/README.md       schema notes and demo data description
PROJECT_REPORT.md        design decisions, verification and limitations
```

## API overview

All routes are under `/api/v1` and (except login and health) require `Authorization: Bearer <token>`.

- `POST /auth/login`, `GET /auth/me`, `GET /dashboard/stats`
- `GET|POST /users`, `PUT /users/{id}` (administrator)
- `GET|POST /customers`, `GET|PUT /customers/{id}`, `GET|POST /customers/{id}/locations`
- `GET|POST /equipment`, `GET|PUT /equipment/{id}`, `GET /equipment/{id}/history`
- `GET|POST /parts`, `GET|PUT /parts/{id}`, `POST /parts/{id}/adjustments`, `GET /parts/{id}/movements`
- `GET|POST /work-orders`, `GET /work-orders/{id}`, `POST /work-orders/{id}/assign|schedule|status|complete|parts`
- `GET /work-orders/{id}/report`, `GET /work-orders/{id}/events`
- `GET /healthz`

Lists accept `page`, `page_size` (max 100), and feature-specific filters such as `q`, `status`, `priority`, `customer_id`, and `low_stock`.

## Work order lifecycle

`new → scheduled → in_progress ⇄ on_hold → completed`, with `cancelled` allowed from any open state. A job must have a technician before it can be scheduled or started. Only the assigned technician can start or pause it, and completion requires a service report.

## Limitations

- The HTTP layer uses Go's standard `net/http` router (method patterns, Go 1.22+) rather than Gin. The build environment could not download third-party modules, so the backend was written with the standard library except for the PostgreSQL driver. See `PROJECT_REPORT.md`.
- The PostgreSQL store was compiled against a stub driver only. The Docker stack has not been run end to end in the build environment. See `PROJECT_REPORT.md` for exactly what was and was not verified.
