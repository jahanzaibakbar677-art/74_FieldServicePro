package postgres

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"time"

	"github.com/fieldservicepro/backend/internal/domain"
)

// ---------------------------------------------------------------- parts

type partsRepo struct{ db *sql.DB }

const partColumns = `id, sku, name, unit, description, stock_qty, reorder_level, unit_cost_cents, created_at, updated_at`

func scanPart(sc scanner) (domain.Part, error) {
	var p domain.Part
	err := sc.Scan(&p.ID, &p.SKU, &p.Name, &p.Unit, &p.Description, &p.StockQty, &p.ReorderLevel,
		&p.UnitCostCents, &p.CreatedAt, &p.UpdatedAt)
	p.LowStock = domain.LowStock(p)
	return p, err
}

func (r partsRepo) Create(ctx context.Context, p domain.Part) (domain.Part, error) {
	var id int64
	err := r.db.QueryRowContext(ctx,
		`INSERT INTO parts (sku, name, unit, description, stock_qty, reorder_level, unit_cost_cents)
		 VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		p.SKU, p.Name, p.Unit, p.Description, p.StockQty, p.ReorderLevel, p.UnitCostCents).Scan(&id)
	if err != nil {
		return domain.Part{}, mapErr(err, "SKU already exists")
	}
	return r.GetByID(ctx, id)
}

func (r partsRepo) Update(ctx context.Context, p domain.Part) (domain.Part, error) {
	res, err := r.db.ExecContext(ctx,
		`UPDATE parts SET sku = $2, name = $3, unit = $4, description = $5, reorder_level = $6,
		 unit_cost_cents = $7, updated_at = now() WHERE id = $1`,
		p.ID, p.SKU, p.Name, p.Unit, p.Description, p.ReorderLevel, p.UnitCostCents)
	if err != nil {
		return domain.Part{}, mapErr(err, "SKU already exists")
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.Part{}, domain.NotFound("part")
	}
	return r.GetByID(ctx, p.ID)
}

func (r partsRepo) GetByID(ctx context.Context, id int64) (domain.Part, error) {
	p, err := scanPart(r.db.QueryRowContext(ctx, `SELECT `+partColumns+` FROM parts WHERE id = $1`, id))
	return p, notFoundOr(err, "part")
}

func (r partsRepo) List(ctx context.Context, f domain.PartFilter) (domain.ListResult[domain.Part], error) {
	var fl filter
	if f.LowStockOnly {
		fl.add("stock_qty <= reorder_level")
	}
	if s := f.Search; s != "" {
		fl.add("(name ILIKE ? OR sku ILIKE ?)", like(s), like(s))
	}
	return queryPage(ctx, r.db,
		"SELECT count(*) FROM parts"+fl.where(),
		"SELECT "+partColumns+" FROM parts"+fl.where()+" ORDER BY name",
		fl.args, f.Page, scanPart)
}

// ApplyMovement locks the part row, checks stock, updates it, records the movement and the
// optional work order event, all in one transaction.
func (r partsRepo) ApplyMovement(ctx context.Context, m domain.StockMovement, ev *domain.Event) (domain.Part, error) {
	var out domain.Part
	err := withTx(ctx, r.db, func(tx *sql.Tx) error {
		var stock int
		if err := tx.QueryRowContext(ctx, `SELECT stock_qty FROM parts WHERE id = $1 FOR UPDATE`, m.PartID).Scan(&stock); err != nil {
			return notFoundOr(err, "part")
		}
		if stock+m.Delta < 0 {
			return domain.Conflict("insufficient stock: " + strconv.Itoa(stock) + " available")
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE parts SET stock_qty = stock_qty + $2, updated_at = now() WHERE id = $1`, m.PartID, m.Delta); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO stock_movements (part_id, delta, kind, reason, work_order_id, actor_id, created_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			m.PartID, m.Delta, m.Kind, m.Reason, m.WorkOrderID, m.ActorID, m.CreatedAt); err != nil {
			return err
		}
		if ev != nil {
			if err := insertEvent(ctx, tx, *ev); err != nil {
				return err
			}
		}
		var err error
		out, err = scanPart(tx.QueryRowContext(ctx, `SELECT `+partColumns+` FROM parts WHERE id = $1`, m.PartID))
		return err
	})
	return out, err
}

func (r partsRepo) ListMovements(ctx context.Context, partID int64, limit int) ([]domain.StockMovement, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, part_id, delta, kind, reason, work_order_id, actor_id, created_at
		 FROM stock_movements WHERE part_id = $1 ORDER BY id DESC LIMIT $2`, partID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.StockMovement{}
	for rows.Next() {
		var m domain.StockMovement
		if err := rows.Scan(&m.ID, &m.PartID, &m.Delta, &m.Kind, &m.Reason, &m.WorkOrderID, &m.ActorID, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------- work orders

type ordersRepo struct{ db *sql.DB }

const orderSelect = `SELECT wo.id, wo.number, wo.title, wo.description,
	wo.customer_id, c.name, wo.location_id, l.name, wo.equipment_id, COALESCE(e.name, ''),
	wo.work_type, wo.priority, wo.status, wo.deadline_at, wo.scheduled_at,
	wo.technician_id, COALESCE(t.name, ''), wo.created_by, wo.completed_at, wo.created_at, wo.updated_at
	FROM work_orders wo
	JOIN customers c ON c.id = wo.customer_id
	JOIN locations l ON l.id = wo.location_id
	LEFT JOIN equipment e ON e.id = wo.equipment_id
	LEFT JOIN users t ON t.id = wo.technician_id`

func scanOrder(sc scanner) (domain.WorkOrder, error) {
	var wo domain.WorkOrder
	var typ, prio, status string
	err := sc.Scan(&wo.ID, &wo.Number, &wo.Title, &wo.Description,
		&wo.CustomerID, &wo.CustomerName, &wo.LocationID, &wo.LocationName, &wo.EquipmentID, &wo.EquipmentName,
		&typ, &prio, &status, &wo.DeadlineAt, &wo.ScheduledAt,
		&wo.TechnicianID, &wo.TechnicianName, &wo.CreatedBy, &wo.CompletedAt, &wo.CreatedAt, &wo.UpdatedAt)
	wo.Type = domain.WorkType(typ)
	wo.Priority = domain.Priority(prio)
	wo.Status = domain.Status(status)
	return wo, err
}

func insertEvent(ctx context.Context, tx *sql.Tx, ev domain.Event) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO work_order_events (work_order_id, actor_id, action, detail, created_at)
		 VALUES ($1, $2, $3, $4, $5)`,
		ev.WorkOrderID, ev.ActorID, ev.Action, ev.Detail, ev.CreatedAt)
	return err
}

func (r ordersRepo) Create(ctx context.Context, wo domain.WorkOrder, ev domain.Event) (domain.WorkOrder, error) {
	var id int64
	err := withTx(ctx, r.db, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx,
			`INSERT INTO work_orders (number, title, description, customer_id, location_id, equipment_id,
			   work_type, priority, status, deadline_at, scheduled_at, technician_id, created_by, created_at, updated_at)
			 VALUES ('WO-' || lpad(nextval('work_order_number_seq')::text, 6, '0'),
			   $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
			 RETURNING id`,
			wo.Title, wo.Description, wo.CustomerID, wo.LocationID, wo.EquipmentID,
			string(wo.Type), string(wo.Priority), string(wo.Status), wo.DeadlineAt, wo.ScheduledAt,
			wo.TechnicianID, wo.CreatedBy, wo.CreatedAt, wo.UpdatedAt).Scan(&id); err != nil {
			return err
		}
		ev.WorkOrderID = id
		return insertEvent(ctx, tx, ev)
	})
	if err != nil {
		return domain.WorkOrder{}, err
	}
	return r.GetByID(ctx, id)
}

func (r ordersRepo) GetByID(ctx context.Context, id int64) (domain.WorkOrder, error) {
	wo, err := scanOrder(r.db.QueryRowContext(ctx, orderSelect+` WHERE wo.id = $1`, id))
	return wo, notFoundOr(err, "work order")
}

// Save updates workflow fields, upserts the service report and appends the event atomically.
func (r ordersRepo) Save(ctx context.Context, wo domain.WorkOrder, report *domain.ServiceReport, ev domain.Event) (domain.WorkOrder, error) {
	err := withTx(ctx, r.db, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			`UPDATE work_orders SET status = $2, technician_id = $3, scheduled_at = $4,
			   completed_at = $5, updated_at = $6 WHERE id = $1`,
			wo.ID, string(wo.Status), wo.TechnicianID, wo.ScheduledAt, wo.CompletedAt, wo.UpdatedAt)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return domain.NotFound("work order")
		}
		if report != nil {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO service_reports (work_order_id, technician_id, summary, findings, resolution, labor_minutes, submitted_at)
				 VALUES ($1, $2, $3, $4, $5, $6, $7)
				 ON CONFLICT (work_order_id) DO UPDATE SET technician_id = EXCLUDED.technician_id,
				   summary = EXCLUDED.summary, findings = EXCLUDED.findings, resolution = EXCLUDED.resolution,
				   labor_minutes = EXCLUDED.labor_minutes, submitted_at = EXCLUDED.submitted_at`,
				wo.ID, report.TechnicianID, report.Summary, report.Findings, report.Resolution,
				report.LaborMinutes, report.SubmittedAt); err != nil {
				return err
			}
		}
		ev.WorkOrderID = wo.ID
		return insertEvent(ctx, tx, ev)
	})
	if err != nil {
		return domain.WorkOrder{}, err
	}
	return r.GetByID(ctx, wo.ID)
}

func (r ordersRepo) List(ctx context.Context, f domain.WorkOrderFilter) (domain.ListResult[domain.WorkOrder], error) {
	var fl filter
	if s := strings.TrimSpace(f.Search); s != "" {
		fl.add("(wo.number ILIKE ? OR wo.title ILIKE ? OR c.name ILIKE ?)", like(s), like(s), like(s))
	}
	if f.Status != "" {
		fl.add("wo.status = ?", string(f.Status))
	}
	if f.Priority != "" {
		fl.add("wo.priority = ?", string(f.Priority))
	}
	if f.TechnicianID != nil {
		fl.add("wo.technician_id = ?", *f.TechnicianID)
	}
	if f.CustomerID != nil {
		fl.add("wo.customer_id = ?", *f.CustomerID)
	}
	if f.EquipmentID != nil {
		fl.add("wo.equipment_id = ?", *f.EquipmentID)
	}
	countSQL := `SELECT count(*) FROM work_orders wo JOIN customers c ON c.id = wo.customer_id` + fl.where()
	return queryPage(ctx, r.db, countSQL, orderSelect+fl.where()+" ORDER BY wo.id DESC", fl.args, f.Page, scanOrder)
}

func (r ordersRepo) Report(ctx context.Context, workOrderID int64) (domain.ServiceReport, error) {
	var rep domain.ServiceReport
	err := r.db.QueryRowContext(ctx,
		`SELECT work_order_id, technician_id, summary, findings, resolution, labor_minutes, submitted_at
		 FROM service_reports WHERE work_order_id = $1`, workOrderID).Scan(
		&rep.WorkOrderID, &rep.TechnicianID, &rep.Summary, &rep.Findings, &rep.Resolution, &rep.LaborMinutes, &rep.SubmittedAt)
	rep.ID = rep.WorkOrderID
	return rep, notFoundOr(err, "service report")
}

func (r ordersRepo) Events(ctx context.Context, workOrderID int64) ([]domain.Event, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT e.id, e.work_order_id, e.actor_id, u.name, e.action, e.detail, e.created_at
		 FROM work_order_events e JOIN users u ON u.id = e.actor_id
		 WHERE e.work_order_id = $1 ORDER BY e.id`, workOrderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Event{}
	for rows.Next() {
		var e domain.Event
		if err := rows.Scan(&e.ID, &e.WorkOrderID, &e.ActorID, &e.ActorName, &e.Action, &e.Detail, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Stats computes dashboard figures. A nil technicianID means the whole portfolio.
func (r ordersRepo) Stats(ctx context.Context, technicianID *int64, now time.Time) (domain.Stats, error) {
	var techArg any
	if technicianID != nil {
		techArg = *technicianID
	}
	st := domain.Stats{ByStatus: map[domain.Status]int{}, ByPriority: map[domain.Priority]int{}}
	const scope = `($1::bigint IS NULL OR wo.technician_id = $1)`

	err := r.db.QueryRowContext(ctx, `SELECT count(*),
		count(*) FILTER (WHERE wo.status NOT IN ('completed', 'cancelled')),
		count(*) FILTER (WHERE wo.status NOT IN ('completed', 'cancelled') AND wo.deadline_at < $2),
		count(*) FILTER (WHERE wo.status NOT IN ('completed', 'cancelled') AND wo.technician_id IS NULL)
		FROM work_orders wo WHERE `+scope, techArg, now).Scan(&st.Total, &st.Open, &st.Overdue, &st.Unassigned)
	if err != nil {
		return st, err
	}

	statusRows, err := r.db.QueryContext(ctx,
		`SELECT wo.status, count(*) FROM work_orders wo WHERE `+scope+` GROUP BY wo.status`, techArg)
	if err != nil {
		return st, err
	}
	defer statusRows.Close()
	for statusRows.Next() {
		var s string
		var n int
		if err := statusRows.Scan(&s, &n); err != nil {
			return st, err
		}
		st.ByStatus[domain.Status(s)] = n
	}
	if err := statusRows.Err(); err != nil {
		return st, err
	}

	prioRows, err := r.db.QueryContext(ctx,
		`SELECT wo.priority, count(*) FROM work_orders wo WHERE `+scope+` GROUP BY wo.priority`, techArg)
	if err != nil {
		return st, err
	}
	defer prioRows.Close()
	for prioRows.Next() {
		var p string
		var n int
		if err := prioRows.Scan(&p, &n); err != nil {
			return st, err
		}
		st.ByPriority[domain.Priority(p)] = n
	}
	if err := prioRows.Err(); err != nil {
		return st, err
	}

	loadRows, err := r.db.QueryContext(ctx,
		`SELECT t.id, t.name, count(*) FROM work_orders wo JOIN users t ON t.id = wo.technician_id
		 WHERE `+scope+` AND wo.status NOT IN ('completed', 'cancelled')
		 GROUP BY t.id, t.name ORDER BY count(*) DESC, t.name`, techArg)
	if err != nil {
		return st, err
	}
	defer loadRows.Close()
	for loadRows.Next() {
		var tl domain.TechnicianLoad
		if err := loadRows.Scan(&tl.TechnicianID, &tl.Name, &tl.Open); err != nil {
			return st, err
		}
		st.Technicians = append(st.Technicians, tl)
	}
	return st, loadRows.Err()
}
