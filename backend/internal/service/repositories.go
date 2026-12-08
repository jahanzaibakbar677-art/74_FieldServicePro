// Package service contains FieldServicePro's use cases. Services enforce role-based
// authorisation and business rules, and talk to storage only through the interfaces below.
package service

import (
	"context"
	"time"

	"github.com/fieldservicepro/backend/internal/domain"
)

// UserRepository persists user accounts.
type UserRepository interface {
	Create(ctx context.Context, u domain.User) (domain.User, error)
	Update(ctx context.Context, u domain.User) (domain.User, error)
	GetByID(ctx context.Context, id int64) (domain.User, error)
	GetByEmail(ctx context.Context, email string) (domain.User, error)
	List(ctx context.Context, f domain.UserFilter) (domain.ListResult[domain.User], error)
}

// CustomerRepository persists customers.
type CustomerRepository interface {
	Create(ctx context.Context, c domain.Customer) (domain.Customer, error)
	Update(ctx context.Context, c domain.Customer) (domain.Customer, error)
	GetByID(ctx context.Context, id int64) (domain.Customer, error)
	List(ctx context.Context, f domain.CustomerFilter) (domain.ListResult[domain.Customer], error)
}

// LocationRepository persists customer service locations.
type LocationRepository interface {
	Create(ctx context.Context, l domain.Location) (domain.Location, error)
	GetByID(ctx context.Context, id int64) (domain.Location, error)
	ListByCustomer(ctx context.Context, customerID int64) ([]domain.Location, error)
}

// EquipmentRepository persists registered equipment.
type EquipmentRepository interface {
	Create(ctx context.Context, e domain.Equipment) (domain.Equipment, error)
	Update(ctx context.Context, e domain.Equipment) (domain.Equipment, error)
	GetByID(ctx context.Context, id int64) (domain.Equipment, error)
	List(ctx context.Context, f domain.EquipmentFilter) (domain.ListResult[domain.Equipment], error)
}

// PartRepository persists inventory items and their stock movements.
type PartRepository interface {
	Create(ctx context.Context, p domain.Part) (domain.Part, error)
	Update(ctx context.Context, p domain.Part) (domain.Part, error)
	GetByID(ctx context.Context, id int64) (domain.Part, error)
	List(ctx context.Context, f domain.PartFilter) (domain.ListResult[domain.Part], error)
	// ApplyMovement atomically changes stock, records the movement and, when ev is non-nil,
	// appends the event to the work order history. It fails with domain.ErrConflict when
	// the resulting stock would be negative, and then changes nothing.
	ApplyMovement(ctx context.Context, m domain.StockMovement, ev *domain.Event) (domain.Part, error)
	ListMovements(ctx context.Context, partID int64, limit int) ([]domain.StockMovement, error)
}

// WorkOrderRepository persists work orders, service reports and job history.
type WorkOrderRepository interface {
	// Create inserts a work order, assigns its number and records ev in the same transaction.
	Create(ctx context.Context, wo domain.WorkOrder, ev domain.Event) (domain.WorkOrder, error)
	GetByID(ctx context.Context, id int64) (domain.WorkOrder, error)
	// Save atomically updates workflow fields (status, technician, schedule, completion),
	// upserts the service report when non-nil, and appends ev.
	Save(ctx context.Context, wo domain.WorkOrder, report *domain.ServiceReport, ev domain.Event) (domain.WorkOrder, error)
	List(ctx context.Context, f domain.WorkOrderFilter) (domain.ListResult[domain.WorkOrder], error)
	Report(ctx context.Context, workOrderID int64) (domain.ServiceReport, error)
	Events(ctx context.Context, workOrderID int64) ([]domain.Event, error)
	Stats(ctx context.Context, technicianID *int64, now time.Time) (domain.Stats, error)
}
