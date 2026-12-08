# Database

FieldServicePro uses PostgreSQL 16.

## Schema and migrations

- `backend/internal/store/postgres/migrations/001_init.sql` is the canonical schema. It is embedded in the Go binary and applied automatically at startup inside a transaction. Applied versions are recorded in the `schema_migrations` table, so restarts are safe.
- Main tables: `users`, `customers`, `locations`, `equipment`, `parts`, `work_orders`, `service_reports`, `work_order_events`, `stock_movements`.
- Integrity is enforced in the database as well as in the application:
  - CHECK constraints on enums (roles, statuses, priorities, work types, movement kinds).
  - Non-negative stock, reorder levels and costs; non-zero stock movements.
  - Foreign keys use the default `NO ACTION` rule, so parent rows that have history cannot be deleted silently; unique email for users, unique serial number for equipment, unique SKU for parts.
  - `work_order_number_seq` generates human-readable numbers (`WO-000001`).
- Stock changes run in a transaction that locks the part row (`SELECT … FOR UPDATE`) before checking availability, so concurrent usage cannot oversell stock.
- Completing a job writes the status change, the service report (upsert) and the history event atomically.

## Demo data

Set `SEED_DEMO=true` to load demo data through the service layer on first start. The seeder is idempotent: it does nothing when users already exist. The demo set includes three customers with five sites, seven pieces of equipment, six parts (two at or below reorder level after seeding), and eight work orders in different states (overdue, scheduled, in progress, completed with report, on hold, cancelled).

## Connecting manually

```bash
docker compose exec db psql -U fsp -d fieldservicepro -c '\dt'
```
