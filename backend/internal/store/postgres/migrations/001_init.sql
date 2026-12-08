-- FieldServicePro initial schema (PostgreSQL 16)
-- Applied automatically at startup by the postgres store; tracked in schema_migrations.

CREATE TABLE users (
    id            BIGSERIAL PRIMARY KEY,
    name          TEXT        NOT NULL,
    email         TEXT        NOT NULL UNIQUE,
    phone         TEXT        NOT NULL DEFAULT '',
    role          TEXT        NOT NULL CHECK (role IN ('administrator', 'dispatcher', 'technician')),
    active        BOOLEAN     NOT NULL DEFAULT TRUE,
    password_hash TEXT        NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE customers (
    id         BIGSERIAL PRIMARY KEY,
    name       TEXT        NOT NULL,
    email      TEXT        NOT NULL DEFAULT '',
    phone      TEXT        NOT NULL DEFAULT '',
    notes      TEXT        NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE locations (
    id          BIGSERIAL PRIMARY KEY,
    customer_id BIGINT      NOT NULL REFERENCES customers (id),
    name        TEXT        NOT NULL,
    address     TEXT        NOT NULL,
    city        TEXT        NOT NULL,
    postal_code TEXT        NOT NULL DEFAULT '',
    notes       TEXT        NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_locations_customer ON locations (customer_id);

CREATE TABLE equipment (
    id             BIGSERIAL PRIMARY KEY,
    location_id    BIGINT      NOT NULL REFERENCES locations (id),
    name           TEXT        NOT NULL,
    equipment_type TEXT        NOT NULL,
    manufacturer   TEXT        NOT NULL DEFAULT '',
    model          TEXT        NOT NULL DEFAULT '',
    serial_number  TEXT        NOT NULL UNIQUE,
    installed_on   DATE,
    notes          TEXT        NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_equipment_location ON equipment (location_id);

CREATE TABLE parts (
    id              BIGSERIAL PRIMARY KEY,
    sku             TEXT   NOT NULL UNIQUE,
    name            TEXT   NOT NULL,
    unit            TEXT   NOT NULL,
    description     TEXT   NOT NULL DEFAULT '',
    stock_qty       INT    NOT NULL DEFAULT 0 CHECK (stock_qty >= 0),
    reorder_level   INT    NOT NULL DEFAULT 0 CHECK (reorder_level >= 0),
    unit_cost_cents BIGINT NOT NULL DEFAULT 0 CHECK (unit_cost_cents >= 0),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE SEQUENCE work_order_number_seq;

CREATE TABLE work_orders (
    id            BIGSERIAL PRIMARY KEY,
    number        TEXT        NOT NULL UNIQUE,
    title         TEXT        NOT NULL,
    description   TEXT        NOT NULL DEFAULT '',
    customer_id   BIGINT      NOT NULL REFERENCES customers (id),
    location_id   BIGINT      NOT NULL REFERENCES locations (id),
    equipment_id  BIGINT      REFERENCES equipment (id),
    work_type     TEXT        NOT NULL CHECK (work_type IN ('repair', 'maintenance', 'installation', 'inspection')),
    priority      TEXT        NOT NULL CHECK (priority IN ('low', 'medium', 'high', 'urgent')),
    status        TEXT        NOT NULL CHECK (status IN ('new', 'scheduled', 'in_progress', 'on_hold', 'completed', 'cancelled')),
    deadline_at   TIMESTAMPTZ,
    scheduled_at  TIMESTAMPTZ,
    technician_id BIGINT      REFERENCES users (id),
    created_by    BIGINT      NOT NULL REFERENCES users (id),
    completed_at  TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_work_orders_status ON work_orders (status);
CREATE INDEX idx_work_orders_technician ON work_orders (technician_id);
CREATE INDEX idx_work_orders_equipment ON work_orders (equipment_id);
CREATE INDEX idx_work_orders_customer ON work_orders (customer_id);

CREATE TABLE service_reports (
    work_order_id BIGINT PRIMARY KEY REFERENCES work_orders (id),
    technician_id BIGINT NOT NULL REFERENCES users (id),
    summary       TEXT   NOT NULL,
    findings      TEXT   NOT NULL DEFAULT '',
    resolution    TEXT   NOT NULL DEFAULT '',
    labor_minutes INT    NOT NULL DEFAULT 0 CHECK (labor_minutes >= 0),
    submitted_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE work_order_events (
    id            BIGSERIAL PRIMARY KEY,
    work_order_id BIGINT      NOT NULL REFERENCES work_orders (id),
    actor_id      BIGINT      NOT NULL REFERENCES users (id),
    action        TEXT        NOT NULL,
    detail        TEXT        NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_events_work_order ON work_order_events (work_order_id);

CREATE TABLE stock_movements (
    id            BIGSERIAL PRIMARY KEY,
    part_id       BIGINT      NOT NULL REFERENCES parts (id),
    delta         INT         NOT NULL CHECK (delta <> 0),
    kind          TEXT        NOT NULL CHECK (kind IN ('restock', 'usage', 'adjustment')),
    reason        TEXT        NOT NULL DEFAULT '',
    work_order_id BIGINT      REFERENCES work_orders (id),
    actor_id      BIGINT      NOT NULL REFERENCES users (id),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_movements_part ON stock_movements (part_id);
