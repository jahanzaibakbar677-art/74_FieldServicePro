// Package domain holds FieldServicePro's entities, enums and business rules.
// It depends only on the standard library and knows nothing about HTTP or storage.
package domain

import "time"

// Role identifies what a user may do.
type Role string

const (
	RoleAdmin      Role = "administrator"
	RoleDispatcher Role = "dispatcher"
	RoleTechnician Role = "technician"
)

// Valid reports whether r is a known role.
func (r Role) Valid() bool {
	switch r {
	case RoleAdmin, RoleDispatcher, RoleTechnician:
		return true
	}
	return false
}

// Status is the lifecycle state of a work order.
type Status string

const (
	StatusNew        Status = "new"
	StatusScheduled  Status = "scheduled"
	StatusInProgress Status = "in_progress"
	StatusOnHold     Status = "on_hold"
	StatusCompleted  Status = "completed"
	StatusCancelled  Status = "cancelled"
)

// Valid reports whether s is a known status.
func (s Status) Valid() bool {
	_, ok := transitions[s]
	return ok
}

// WorkType classifies the kind of field job.
type WorkType string

const (
	TypeRepair       WorkType = "repair"
	TypeMaintenance  WorkType = "maintenance"
	TypeInstallation WorkType = "installation"
	TypeInspection   WorkType = "inspection"
)

// Valid reports whether t is a known work type.
func (t WorkType) Valid() bool {
	switch t {
	case TypeRepair, TypeMaintenance, TypeInstallation, TypeInspection:
		return true
	}
	return false
}

// Priority ranks how urgently a job should be handled.
type Priority string

const (
	PriorityLow    Priority = "low"
	PriorityMedium Priority = "medium"
	PriorityHigh   Priority = "high"
	PriorityUrgent Priority = "urgent"
)

// Valid reports whether p is a known priority.
func (p Priority) Valid() bool {
	switch p {
	case PriorityLow, PriorityMedium, PriorityHigh, PriorityUrgent:
		return true
	}
	return false
}

// User is an application account. PasswordHash is never serialised.
type User struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	Email        string    `json:"email"`
	Phone        string    `json:"phone"`
	Role         Role      `json:"role"`
	Active       bool      `json:"active"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
}

// Customer is a client that owns one or more service locations.
type Customer struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Phone     string    `json:"phone"`
	Notes     string    `json:"notes"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Location is a site belonging to a customer where equipment is installed.
type Location struct {
	ID           int64     `json:"id"`
	CustomerID   int64     `json:"customer_id"`
	CustomerName string    `json:"customer_name,omitempty"`
	Name         string    `json:"name"`
	Address      string    `json:"address"`
	City         string    `json:"city"`
	PostalCode   string    `json:"postal_code"`
	Notes        string    `json:"notes"`
	CreatedAt    time.Time `json:"created_at"`
}

// Equipment is a registered machine installed at a location.
type Equipment struct {
	ID            int64     `json:"id"`
	LocationID    int64     `json:"location_id"`
	LocationName  string    `json:"location_name,omitempty"`
	CustomerID    int64     `json:"customer_id,omitempty"`
	CustomerName  string    `json:"customer_name,omitempty"`
	Name          string    `json:"name"`
	EquipmentType string    `json:"equipment_type"`
	Manufacturer  string    `json:"manufacturer"`
	Model         string    `json:"model"`
	SerialNumber  string    `json:"serial_number"`
	InstalledOn   string    `json:"installed_on"`
	Notes         string    `json:"notes"`
	CreatedAt     time.Time `json:"created_at"`
}

// Part is an inventory item with tracked stock.
type Part struct {
	ID            int64     `json:"id"`
	SKU           string    `json:"sku"`
	Name          string    `json:"name"`
	Unit          string    `json:"unit"`
	Description   string    `json:"description"`
	StockQty      int       `json:"stock_qty"`
	ReorderLevel  int       `json:"reorder_level"`
	UnitCostCents int64     `json:"unit_cost_cents"`
	LowStock      bool      `json:"low_stock"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// StockMovement records every change to a part's stock level.
type StockMovement struct {
	ID          int64     `json:"id"`
	PartID      int64     `json:"part_id"`
	Delta       int       `json:"delta"`
	Kind        string    `json:"kind"`
	Reason      string    `json:"reason"`
	WorkOrderID *int64    `json:"work_order_id"`
	ActorID     int64     `json:"actor_id"`
	CreatedAt   time.Time `json:"created_at"`
}

// WorkOrder is a field job for a customer's equipment at a location.
type WorkOrder struct {
	ID             int64      `json:"id"`
	Number         string     `json:"number"`
	Title          string     `json:"title"`
	Description    string     `json:"description"`
	CustomerID     int64      `json:"customer_id"`
	CustomerName   string     `json:"customer_name"`
	LocationID     int64      `json:"location_id"`
	LocationName   string     `json:"location_name"`
	EquipmentID    *int64     `json:"equipment_id"`
	EquipmentName  string     `json:"equipment_name"`
	Type           WorkType   `json:"type"`
	Priority       Priority   `json:"priority"`
	Status         Status     `json:"status"`
	DeadlineAt     *time.Time `json:"deadline_at"`
	ScheduledAt    *time.Time `json:"scheduled_at"`
	TechnicianID   *int64     `json:"technician_id"`
	TechnicianName string     `json:"technician_name"`
	CreatedBy      int64      `json:"created_by"`
	CompletedAt    *time.Time `json:"completed_at"`
	Overdue        bool       `json:"overdue"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// WorkOrderInput carries the fields a dispatcher supplies when creating a work order.
type WorkOrderInput struct {
	Title        string     `json:"title"`
	Description  string     `json:"description"`
	CustomerID   int64      `json:"customer_id"`
	LocationID   int64      `json:"location_id"`
	EquipmentID  *int64     `json:"equipment_id"`
	Type         WorkType   `json:"type"`
	Priority     Priority   `json:"priority"`
	DeadlineAt   *time.Time `json:"deadline_at"`
	TechnicianID *int64     `json:"technician_id"`
	ScheduledAt  *time.Time `json:"scheduled_at"`
}

// ServiceReport is the technician's completion record for a work order.
type ServiceReport struct {
	ID           int64     `json:"id"`
	WorkOrderID  int64     `json:"work_order_id"`
	TechnicianID int64     `json:"technician_id"`
	Summary      string    `json:"summary"`
	Findings     string    `json:"findings"`
	Resolution   string    `json:"resolution"`
	LaborMinutes int       `json:"labor_minutes"`
	SubmittedAt  time.Time `json:"submitted_at"`
}

// ReportInput is what a technician submits to complete a job.
type ReportInput struct {
	Summary      string `json:"summary"`
	Findings     string `json:"findings"`
	Resolution   string `json:"resolution"`
	LaborMinutes int    `json:"labor_minutes"`
}

// Event is one entry in a work order's job history.
type Event struct {
	ID          int64     `json:"id"`
	WorkOrderID int64     `json:"work_order_id"`
	ActorID     int64     `json:"actor_id"`
	ActorName   string    `json:"actor_name"`
	Action      string    `json:"action"`
	Detail      string    `json:"detail"`
	CreatedAt   time.Time `json:"created_at"`
}

// TechnicianLoad is the number of open jobs assigned to one technician.
type TechnicianLoad struct {
	TechnicianID int64  `json:"technician_id"`
	Name         string `json:"name"`
	Open         int    `json:"open"`
}

// Stats summarises work orders for the dashboard.
type Stats struct {
	Total       int              `json:"total"`
	Open        int              `json:"open"`
	Overdue     int              `json:"overdue"`
	Unassigned  int              `json:"unassigned"`
	ByStatus    map[Status]int   `json:"by_status"`
	ByPriority  map[Priority]int `json:"by_priority"`
	Technicians []TechnicianLoad `json:"technicians"`
}

// Page describes a 1-based page request.
type Page struct {
	Number int
	Size   int
}

const (
	DefaultPageSize = 10
	MaxPageSize     = 100
)

// Normalized clamps the page request to sane bounds.
func (p Page) Normalized() Page {
	if p.Number < 1 {
		p.Number = 1
	}
	if p.Size < 1 {
		p.Size = DefaultPageSize
	}
	if p.Size > MaxPageSize {
		p.Size = MaxPageSize
	}
	return p
}

// Offset returns the zero-based row offset for the page.
func (p Page) Offset() int {
	n := p.Normalized()
	return (n.Number - 1) * n.Size
}

// ListResult is one page of results plus the total match count.
type ListResult[T any] struct {
	Items    []T `json:"items"`
	Total    int `json:"total"`
	Page     int `json:"page"`
	PageSize int `json:"page_size"`
}

// UserFilter narrows user listings.
type UserFilter struct {
	Search     string
	Role       Role
	ActiveOnly bool
	Page       Page
}

// CustomerFilter narrows customer listings.
type CustomerFilter struct {
	Search string
	Page   Page
}

// EquipmentFilter narrows equipment listings.
type EquipmentFilter struct {
	Search     string
	LocationID *int64
	CustomerID *int64
	Page       Page
}

// PartFilter narrows inventory listings.
type PartFilter struct {
	Search       string
	LowStockOnly bool
	Page         Page
}

// WorkOrderFilter narrows work order listings.
type WorkOrderFilter struct {
	Search       string
	Status       Status
	Priority     Priority
	TechnicianID *int64
	CustomerID   *int64
	EquipmentID  *int64
	Page         Page
}
