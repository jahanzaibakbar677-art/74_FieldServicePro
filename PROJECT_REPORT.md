# FieldServicePro — Project Report

## 1. Summary

FieldServicePro is a field service management application for three roles: administrators, dispatchers, and technicians. It covers customers and sites, equipment with maintenance history, work orders from creation to completion, service reports, parts inventory with usage tracking, and statistics dashboards. The scope was kept to the brief: no microservices, AI features, payments, or messaging.

## 2. Requirements coverage

| Requirement | Implementation | Status |
| --- | --- | --- |
| Three roles with RBAC | Role checks in `service/services.go` and `service/workorders.go`; technicians are scoped to their own jobs and receive 404 for others' jobs | Implemented and tested |
| Authentication | PBKDF2-SHA256 (600,000 iterations by default) with per-user salt; HS256 tokens with expiry; constant-time comparison; generic login error | Implemented and tested |
| Customers and service locations | CRUD-style endpoints with search and pagination; locations nested under customers | Implemented; UI implemented |
| Work orders: create, assign, schedule, status | Transition table in `domain/rules.go`; atomic save with event log | Implemented and tested |
| Technician dashboard | Own job list and counts; start/pause/complete actions | Implemented and tested (API); UI implemented |
| Priorities, deadlines, job history | Priority enum; deadline with derived `overdue` flag; `work_order_events` timeline | Implemented and tested |
| Equipment with maintenance history | Registration with unique serial number; history endpoint lists work orders per unit | Implemented and tested |
| Parts inventory with usage records | Movement ledger; row-locked stock updates; insufficient-stock rejection (409) | Implemented and tested, including a live smoke test |
| Technician service reports | Report saved atomically with completion (upsert on `work_order_id`) | Implemented and tested |
| Admin statistics | Totals, open, overdue, unassigned, completed, low stock; per-technician workload | Implemented and tested |
| Search, filtering, pagination, validation, errors | Query helpers, `422` field errors, `409` conflicts, consistent error bodies | Implemented and tested |
| Responsive React frontend | Role-guarded routes, responsive CSS, all feature screens | Implemented; bundle checked, not rendered in a browser |
| Docker Compose | Compose file, Dockerfiles, nginx proxy | Written; not executed (see §6) |

## 3. Architecture

The backend uses four layers, with dependencies pointing inward:

1. **Domain** (`internal/domain`): entities, enums with `Valid()`, the work-order transition table, overdue and low-stock rules, validation, and sentinel errors. It has no I/O.
2. **Service** (`internal/service`): use cases, authorization, and repository interfaces. It depends only on the domain.
3. **Store** (`internal/store/postgres`, `internal/store/memory`): repository implementations. The PostgreSQL store owns SQL, transactions, and migrations. The memory store implements the same interfaces, so the full service and API test suite runs without a database.
4. **API** (`internal/api`): routing, JSON decoding (1 MB limit, unknown fields rejected), and error mapping.

Concurrency-sensitive operations use a single transaction:

- `PartRepository.ApplyMovement` locks the part row, checks stock, writes the movement and an optional job event.
- `WorkOrderRepository.Save` updates status, upserts the service report, and writes the event together.

The frontend is organised as routes → pages → `api/client.js`. Session state lives in `AuthContext`, and the bearer token is kept in `localStorage`. The client signs out on any `401`. Workflow rules that the UI uses to show actions (`availableActions`) mirror the backend rules, but the backend is always the authority.

## 4. Data model

Nine tables: `users`, `customers`, `locations`, `equipment`, `parts`, `work_orders`, `service_reports`, `work_order_events`, `stock_movements`. Enums are enforced with CHECK constraints. Quantities and costs are non-negative, and stock movements must be non-zero. Work-order numbers come from a PostgreSQL sequence. Details are in `database/README.md`.

## 5. Security notes

- Passwords are hashed with PBKDF2-SHA256; the hash format includes the iteration count so it can be raised later.
- Tokens are HS256 and verified with a fixed header check, so `alg: none` and tampered payloads are rejected (both tested).
- Inactive users cannot sign in. Administrators cannot deactivate or demote their own account.
- Technicians receive `404` for work orders that are not assigned to them, so job existence is not revealed.
- The demo accounts use a documented password. They are for local demonstration only.

## 6. Verification performed

All results below come from commands actually run in the build environment.

**Backend**

- `gofmt -l` reported no files after formatting.
- `go vet ./...` exited 0.
- `go test -count=1 ./...` passed all 38 tests (domain, auth, service, and API layers).
- `go test -race ./internal/service/` passed.
- Live smoke test with the memory store and demo seed, using real HTTP requests:
  - Dashboard statistics returned the expected totals.
  - A technician calling an administrator route received `403`.
  - An empty body returned `422` with field errors.
  - Starting an unassigned new job returned `409`.
  - Drawing more stock than available returned `409 insufficient stock: 1 available`, and stock did not change.
  - Completing a job with a report changed its status to `completed`, and the history and equipment-history endpoints showed the expected events.

**Frontend**

- `node --test` on the pure logic modules (`format`, `workflow`) passed 13 of 13.
- `esbuild` bundled the entire application from `src/main.jsx` with no errors or warnings. This confirmed that every import and named export resolves. React Router was treated as external because it could not be installed.

**Not verified**

- The PostgreSQL store was compiled against a stub of the pgx driver. It has not been run against a real PostgreSQL instance in this environment.
- The Go module `go.sum` file is not included. The backend Dockerfile runs `go mod tidy` to create it, so the first Docker build needs network access.
- `npm install` could not run in this environment, so the Vite production build and the React Router integration were not tested. The bundle check above covers imports and syntax only.
- The React screens were not rendered or clicked through in a browser.
- Docker images were not built and the Compose stack was not started.

## 7. Deviations from the brief

- **Gin was not used.** The brief specified Go with Gin. The build environment could not download third-party Go modules, so the HTTP layer uses the standard library `net/http` router (method and path patterns, available since Go 1.22). The API shape and structure are the same; moving to Gin would mainly affect `internal/api/router.go` and `handlers.go`, though this has not been attempted. The PostgreSQL driver (`pgx`) is the only third-party Go dependency.
- **Frontend dependency verification was partial.** See §6.

## 8. Known limitations and next steps

- There is no calendar or drag-and-drop board. Scheduling sets a timestamp on the work order.
- There is no pagination on the work-order events endpoint. Histories are expected to stay small per job.
- Passwords cannot be reset by email. Administrators set initial passwords.
- Next steps: run the Compose stack in CI, add end-to-end browser tests, add Gin as a router layer if required, and add an audit log for user-management actions.
