// Package postgres implements the service repositories on PostgreSQL using database/sql
// with the pgx driver. Multi-row changes run inside transactions.
package postgres

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" database/sql driver

	"github.com/fieldservicepro/backend/internal/domain"
	"github.com/fieldservicepro/backend/internal/service"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

const uniqueViolation = "23505"

// Store is a PostgreSQL-backed data store.
type Store struct {
	db *sql.DB
}

// Open connects to PostgreSQL (retrying while the database starts up) and applies pending migrations.
func Open(ctx context.Context, dsn string) (*Store, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)

	for attempt := 1; ; attempt++ {
		err = db.PingContext(ctx)
		if err == nil {
			break
		}
		if attempt >= 15 {
			_ = db.Close()
			return nil, fmt.Errorf("database not reachable after %d attempts: %w", attempt, err)
		}
		select {
		case <-ctx.Done():
			_ = db.Close()
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}

	s := &Store{db: db}
	if err := s.migrate(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("apply migrations: %w", err)
	}
	return s, nil
}

// Close releases the connection pool.
func (s *Store) Close() error { return s.db.Close() }

// Repositories returns the repository set backed by this store.
func (s *Store) Repositories() service.Repositories {
	return service.Repositories{
		Users:      usersRepo{s.db},
		Customers:  customersRepo{s.db},
		Locations:  locationsRepo{s.db},
		Equipment:  equipmentRepo{s.db},
		Parts:      partsRepo{s.db},
		WorkOrders: ordersRepo{s.db},
	}
}

func (s *Store) migrate(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version    TEXT PRIMARY KEY,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT now())`); err != nil {
		return err
	}
	entries, err := fs.ReadDir(migrationFiles, "migrations")
	if err != nil {
		return err
	}
	for _, e := range entries {
		var applied bool
		if err := s.db.QueryRowContext(ctx,
			`SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)`, e.Name()).Scan(&applied); err != nil {
			return err
		}
		if applied {
			continue
		}
		body, err := migrationFiles.ReadFile("migrations/" + e.Name())
		if err != nil {
			return err
		}
		err = withTx(ctx, s.db, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, string(body)); err != nil {
				return fmt.Errorf("%s: %w", e.Name(), err)
			}
			_, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version) VALUES ($1)`, e.Name())
			return err
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// ---------------------------------------------------------------- shared helpers

type scanner interface {
	Scan(dest ...any) error
}

func withTx(ctx context.Context, db *sql.DB, fn func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func isUniqueViolation(err error) bool {
	var pgErr interface{ SQLState() string }
	return errors.As(err, &pgErr) && pgErr.SQLState() == uniqueViolation
}

// mapErr converts database errors into domain errors.
func mapErr(err error, conflictMsg string) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, sql.ErrNoRows):
		return domain.NotFound("record")
	case isUniqueViolation(err):
		return domain.Conflict(conflictMsg)
	default:
		return err
	}
}

// filter builds a WHERE clause. Each "?" in a condition is replaced by the next positional parameter.
type filter struct {
	conds []string
	args  []any
}

func (f *filter) add(cond string, args ...any) {
	for _, a := range args {
		f.args = append(f.args, a)
		cond = strings.Replace(cond, "?", fmt.Sprintf("$%d", len(f.args)), 1)
	}
	f.conds = append(f.conds, cond)
}

func (f *filter) where() string {
	if len(f.conds) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(f.conds, " AND ")
}

// queryPage runs a counted, paginated query. listSQL must not contain LIMIT or OFFSET.
func queryPage[T any](ctx context.Context, db *sql.DB, countSQL, listSQL string, args []any,
	page domain.Page, scan func(scanner) (T, error)) (domain.ListResult[T], error) {
	p := page.Normalized()
	var total int
	if err := db.QueryRowContext(ctx, countSQL, args...).Scan(&total); err != nil {
		return domain.ListResult[T]{}, err
	}
	n := len(args)
	full := fmt.Sprintf("%s LIMIT $%d OFFSET $%d", listSQL, n+1, n+2)
	rows, err := db.QueryContext(ctx, full, append(append([]any{}, args...), p.Size, p.Offset())...)
	if err != nil {
		return domain.ListResult[T]{}, err
	}
	defer rows.Close()
	items := []T{}
	for rows.Next() {
		item, err := scan(rows)
		if err != nil {
			return domain.ListResult[T]{}, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return domain.ListResult[T]{}, err
	}
	return domain.ListResult[T]{Items: items, Total: total, Page: p.Number, PageSize: p.Size}, nil
}

func like(s string) string { return "%" + strings.TrimSpace(s) + "%" }

// ---------------------------------------------------------------- users

type usersRepo struct{ db *sql.DB }

const userColumns = `id, name, email, phone, role, active, password_hash, created_at`

func scanUser(sc scanner) (domain.User, error) {
	var u domain.User
	var role string
	err := sc.Scan(&u.ID, &u.Name, &u.Email, &u.Phone, &role, &u.Active, &u.PasswordHash, &u.CreatedAt)
	u.Role = domain.Role(role)
	return u, err
}

func (r usersRepo) Create(ctx context.Context, u domain.User) (domain.User, error) {
	err := r.db.QueryRowContext(ctx,
		`INSERT INTO users (name, email, phone, role, active, password_hash)
		 VALUES ($1, $2, $3, $4, $5, $6) RETURNING id, created_at`,
		u.Name, u.Email, u.Phone, string(u.Role), u.Active, u.PasswordHash).Scan(&u.ID, &u.CreatedAt)
	if err != nil {
		return domain.User{}, mapErr(err, "email is already registered")
	}
	return u, nil
}

func (r usersRepo) Update(ctx context.Context, u domain.User) (domain.User, error) {
	res, err := r.db.ExecContext(ctx,
		`UPDATE users SET name = $2, email = $3, phone = $4, role = $5, active = $6, password_hash = $7
		 WHERE id = $1`,
		u.ID, u.Name, u.Email, u.Phone, string(u.Role), u.Active, u.PasswordHash)
	if err != nil {
		return domain.User{}, mapErr(err, "email is already registered")
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.User{}, domain.NotFound("user")
	}
	return u, nil
}

func (r usersRepo) GetByID(ctx context.Context, id int64) (domain.User, error) {
	u, err := scanUser(r.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1`, id))
	if err != nil {
		return domain.User{}, notFoundOr(err, "user")
	}
	return u, nil
}

func (r usersRepo) GetByEmail(ctx context.Context, email string) (domain.User, error) {
	u, err := scanUser(r.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE email = $1`, email))
	if err != nil {
		return domain.User{}, notFoundOr(err, "user")
	}
	return u, nil
}

func (r usersRepo) List(ctx context.Context, f domain.UserFilter) (domain.ListResult[domain.User], error) {
	var fl filter
	if f.Role != "" {
		fl.add("role = ?", string(f.Role))
	}
	if f.ActiveOnly {
		fl.add("active = TRUE")
	}
	if s := strings.TrimSpace(f.Search); s != "" {
		fl.add("(name ILIKE ? OR email ILIKE ?)", like(s), like(s))
	}
	return queryPage(ctx, r.db,
		"SELECT count(*) FROM users"+fl.where(),
		"SELECT "+userColumns+" FROM users"+fl.where()+" ORDER BY name",
		fl.args, f.Page, scanUser)
}

func notFoundOr(err error, what string) error {
	if errors.Is(err, sql.ErrNoRows) {
		return domain.NotFound(what)
	}
	return err
}

// ---------------------------------------------------------------- customers

type customersRepo struct{ db *sql.DB }

const customerColumns = `id, name, email, phone, notes, created_at, updated_at`

func scanCustomer(sc scanner) (domain.Customer, error) {
	var c domain.Customer
	err := sc.Scan(&c.ID, &c.Name, &c.Email, &c.Phone, &c.Notes, &c.CreatedAt, &c.UpdatedAt)
	return c, err
}

func (r customersRepo) Create(ctx context.Context, c domain.Customer) (domain.Customer, error) {
	err := r.db.QueryRowContext(ctx,
		`INSERT INTO customers (name, email, phone, notes) VALUES ($1, $2, $3, $4)
		 RETURNING id, created_at, updated_at`,
		c.Name, c.Email, c.Phone, c.Notes).Scan(&c.ID, &c.CreatedAt, &c.UpdatedAt)
	return c, err
}

func (r customersRepo) Update(ctx context.Context, c domain.Customer) (domain.Customer, error) {
	err := r.db.QueryRowContext(ctx,
		`UPDATE customers SET name = $2, email = $3, phone = $4, notes = $5, updated_at = now()
		 WHERE id = $1 RETURNING `+customerColumns,
		c.ID, c.Name, c.Email, c.Phone, c.Notes).Scan(&c.ID, &c.Name, &c.Email, &c.Phone, &c.Notes, &c.CreatedAt, &c.UpdatedAt)
	return c, notFoundOr(err, "customer")
}

func (r customersRepo) GetByID(ctx context.Context, id int64) (domain.Customer, error) {
	c, err := scanCustomer(r.db.QueryRowContext(ctx, `SELECT `+customerColumns+` FROM customers WHERE id = $1`, id))
	return c, notFoundOr(err, "customer")
}

func (r customersRepo) List(ctx context.Context, f domain.CustomerFilter) (domain.ListResult[domain.Customer], error) {
	var fl filter
	if s := strings.TrimSpace(f.Search); s != "" {
		fl.add("(name ILIKE ? OR email ILIKE ? OR phone ILIKE ?)", like(s), like(s), like(s))
	}
	return queryPage(ctx, r.db,
		"SELECT count(*) FROM customers"+fl.where(),
		"SELECT "+customerColumns+" FROM customers"+fl.where()+" ORDER BY name",
		fl.args, f.Page, scanCustomer)
}

// ---------------------------------------------------------------- locations

type locationsRepo struct{ db *sql.DB }

const locationSelect = `SELECT l.id, l.customer_id, c.name, l.name, l.address, l.city, l.postal_code, l.notes, l.created_at
	FROM locations l JOIN customers c ON c.id = l.customer_id`

func scanLocation(sc scanner) (domain.Location, error) {
	var l domain.Location
	err := sc.Scan(&l.ID, &l.CustomerID, &l.CustomerName, &l.Name, &l.Address, &l.City, &l.PostalCode, &l.Notes, &l.CreatedAt)
	return l, err
}

func (r locationsRepo) Create(ctx context.Context, l domain.Location) (domain.Location, error) {
	var id int64
	err := r.db.QueryRowContext(ctx,
		`INSERT INTO locations (customer_id, name, address, city, postal_code, notes)
		 VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		l.CustomerID, l.Name, l.Address, l.City, l.PostalCode, l.Notes).Scan(&id)
	if err != nil {
		return domain.Location{}, err
	}
	return r.GetByID(ctx, id)
}

func (r locationsRepo) GetByID(ctx context.Context, id int64) (domain.Location, error) {
	l, err := scanLocation(r.db.QueryRowContext(ctx, locationSelect+` WHERE l.id = $1`, id))
	return l, notFoundOr(err, "location")
}

func (r locationsRepo) ListByCustomer(ctx context.Context, customerID int64) ([]domain.Location, error) {
	rows, err := r.db.QueryContext(ctx, locationSelect+` WHERE l.customer_id = $1 ORDER BY l.name`, customerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Location{}
	for rows.Next() {
		l, err := scanLocation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------- equipment

type equipmentRepo struct{ db *sql.DB }

const equipmentSelect = `SELECT e.id, e.location_id, l.name, l.customer_id, c.name, e.name, e.equipment_type,
	e.manufacturer, e.model, e.serial_number, COALESCE(to_char(e.installed_on, 'YYYY-MM-DD'), ''), e.notes, e.created_at
	FROM equipment e
	JOIN locations l ON l.id = e.location_id
	JOIN customers c ON c.id = l.customer_id`

func scanEquipment(sc scanner) (domain.Equipment, error) {
	var e domain.Equipment
	err := sc.Scan(&e.ID, &e.LocationID, &e.LocationName, &e.CustomerID, &e.CustomerName, &e.Name, &e.EquipmentType,
		&e.Manufacturer, &e.Model, &e.SerialNumber, &e.InstalledOn, &e.Notes, &e.CreatedAt)
	return e, err
}

func (r equipmentRepo) Create(ctx context.Context, e domain.Equipment) (domain.Equipment, error) {
	var id int64
	err := r.db.QueryRowContext(ctx,
		`INSERT INTO equipment (location_id, name, equipment_type, manufacturer, model, serial_number, installed_on, notes)
		 VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, '')::date, $8) RETURNING id`,
		e.LocationID, e.Name, e.EquipmentType, e.Manufacturer, e.Model, e.SerialNumber, e.InstalledOn, e.Notes).Scan(&id)
	if err != nil {
		return domain.Equipment{}, mapErr(err, "serial number is already registered")
	}
	return r.GetByID(ctx, id)
}

func (r equipmentRepo) Update(ctx context.Context, e domain.Equipment) (domain.Equipment, error) {
	res, err := r.db.ExecContext(ctx,
		`UPDATE equipment SET location_id = $2, name = $3, equipment_type = $4, manufacturer = $5, model = $6,
		 serial_number = $7, installed_on = NULLIF($8, '')::date, notes = $9 WHERE id = $1`,
		e.ID, e.LocationID, e.Name, e.EquipmentType, e.Manufacturer, e.Model, e.SerialNumber, e.InstalledOn, e.Notes)
	if err != nil {
		return domain.Equipment{}, mapErr(err, "serial number is already registered")
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.Equipment{}, domain.NotFound("equipment")
	}
	return r.GetByID(ctx, e.ID)
}

func (r equipmentRepo) GetByID(ctx context.Context, id int64) (domain.Equipment, error) {
	e, err := scanEquipment(r.db.QueryRowContext(ctx, equipmentSelect+` WHERE e.id = $1`, id))
	return e, notFoundOr(err, "equipment")
}

func (r equipmentRepo) List(ctx context.Context, f domain.EquipmentFilter) (domain.ListResult[domain.Equipment], error) {
	var fl filter
	if f.LocationID != nil {
		fl.add("e.location_id = ?", *f.LocationID)
	}
	if f.CustomerID != nil {
		fl.add("l.customer_id = ?", *f.CustomerID)
	}
	if s := strings.TrimSpace(f.Search); s != "" {
		fl.add("(e.name ILIKE ? OR e.serial_number ILIKE ? OR e.manufacturer ILIKE ? OR e.model ILIKE ?)",
			like(s), like(s), like(s), like(s))
	}
	countSQL := `SELECT count(*) FROM equipment e JOIN locations l ON l.id = e.location_id` + fl.where()
	return queryPage(ctx, r.db, countSQL, equipmentSelect+fl.where()+" ORDER BY e.id DESC",
		fl.args, f.Page, scanEquipment)
}
