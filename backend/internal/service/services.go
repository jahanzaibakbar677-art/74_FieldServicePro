package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/fieldservicepro/backend/internal/auth"
	"github.com/fieldservicepro/backend/internal/domain"
)

// Clock returns the current time; tests inject a fixed clock.
type Clock func() time.Time

// Actor is the authenticated user performing an operation.
type Actor struct {
	UserID int64
	Name   string
	Role   domain.Role
}

// Repositories bundles every repository a service needs.
type Repositories struct {
	Users      UserRepository
	Customers  CustomerRepository
	Locations  LocationRepository
	Equipment  EquipmentRepository
	Parts      PartRepository
	WorkOrders WorkOrderRepository
}

// Services groups all use-case services.
type Services struct {
	Auth       *AuthService
	Users      *UserService
	Customers  *CustomerService
	Equipment  *EquipmentService
	Parts      *PartService
	WorkOrders *WorkOrderService
	Dashboard  *DashboardService
}

// NewServices wires the services together.
func NewServices(r Repositories, hasher auth.Hasher, signer *auth.Signer, now Clock) *Services {
	return &Services{
		Auth:      &AuthService{users: r.Users, hasher: hasher, signer: signer},
		Users:     &UserService{users: r.Users, hasher: hasher},
		Customers: &CustomerService{customers: r.Customers, locations: r.Locations},
		Equipment: &EquipmentService{equipment: r.Equipment, locations: r.Locations, orders: r.WorkOrders},
		Parts:     &PartService{parts: r.Parts, now: now},
		WorkOrders: &WorkOrderService{
			orders: r.WorkOrders, customers: r.Customers, locations: r.Locations,
			equipment: r.Equipment, users: r.Users, parts: r.Parts, now: now,
		},
		Dashboard: &DashboardService{orders: r.WorkOrders, now: now},
	}
}

func isManager(a Actor) bool {
	return a.Role == domain.RoleAdmin || a.Role == domain.RoleDispatcher
}

func requireManager(a Actor) error {
	if isManager(a) {
		return nil
	}
	return domain.Forbidden("only administrators and dispatchers can do this")
}

func requireAdmin(a Actor) error {
	if a.Role == domain.RoleAdmin {
		return nil
	}
	return domain.Forbidden("only administrators can do this")
}

func normalizeEmail(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// ---------------------------------------------------------------- authentication

// AuthService handles login and token-based authentication.
type AuthService struct {
	users  UserRepository
	hasher auth.Hasher
	signer *auth.Signer
}

// Login checks credentials and returns a signed token with the user.
func (s *AuthService) Login(ctx context.Context, email, password string) (string, domain.User, error) {
	invalid := domain.Unauthorized("invalid email or password")
	u, err := s.users.GetByEmail(ctx, normalizeEmail(email))
	if errors.Is(err, domain.ErrNotFound) {
		return "", domain.User{}, invalid
	}
	if err != nil {
		return "", domain.User{}, err
	}
	if !u.Active || !s.hasher.Verify(password, u.PasswordHash) {
		return "", domain.User{}, invalid
	}
	token, err := s.signer.Sign(u.ID, string(u.Role))
	if err != nil {
		return "", domain.User{}, err
	}
	return token, u, nil
}

// Authenticate resolves a bearer token to an active user.
func (s *AuthService) Authenticate(ctx context.Context, token string) (Actor, error) {
	claims, err := s.signer.Verify(token)
	if err != nil {
		return Actor{}, domain.Unauthorized(err.Error())
	}
	u, err := s.users.GetByID(ctx, claims.Subject)
	if errors.Is(err, domain.ErrNotFound) || (err == nil && !u.Active) {
		return Actor{}, domain.Unauthorized("account is unavailable")
	}
	if err != nil {
		return Actor{}, err
	}
	return Actor{UserID: u.ID, Name: u.Name, Role: u.Role}, nil
}

// ---------------------------------------------------------------- users

// UserService manages staff accounts.
type UserService struct {
	users  UserRepository
	hasher auth.Hasher
}

// Me returns the calling user's profile.
func (s *UserService) Me(ctx context.Context, actor Actor) (domain.User, error) {
	return s.users.GetByID(ctx, actor.UserID)
}

// Create adds a new account (administrators only).
func (s *UserService) Create(ctx context.Context, actor Actor, in domain.User, password string) (domain.User, error) {
	if err := requireAdmin(actor); err != nil {
		return domain.User{}, err
	}
	in.Email = normalizeEmail(in.Email)
	if err := domain.ValidateUser(in, password, true); err != nil {
		return domain.User{}, err
	}
	if err := s.ensureEmailFree(ctx, in.Email, 0); err != nil {
		return domain.User{}, err
	}
	hash, err := s.hasher.Hash(password)
	if err != nil {
		return domain.User{}, err
	}
	in.PasswordHash = hash
	in.Active = true
	return s.users.Create(ctx, in)
}

// Update replaces an account's editable fields (administrators only).
func (s *UserService) Update(ctx context.Context, actor Actor, id int64, in domain.User, password string) (domain.User, error) {
	if err := requireAdmin(actor); err != nil {
		return domain.User{}, err
	}
	cur, err := s.users.GetByID(ctx, id)
	if err != nil {
		return domain.User{}, err
	}
	in.Email = normalizeEmail(in.Email)
	if err := domain.ValidateUser(in, password, false); err != nil {
		return domain.User{}, err
	}
	if id == actor.UserID {
		if !in.Active {
			return domain.User{}, domain.Conflict("you cannot deactivate your own account")
		}
		if in.Role != domain.RoleAdmin {
			return domain.User{}, domain.Conflict("you cannot change your own administrator role")
		}
	}
	if in.Email != cur.Email {
		if err := s.ensureEmailFree(ctx, in.Email, id); err != nil {
			return domain.User{}, err
		}
	}
	cur.Name, cur.Email, cur.Phone = strings.TrimSpace(in.Name), in.Email, strings.TrimSpace(in.Phone)
	cur.Role, cur.Active = in.Role, in.Active
	if password != "" {
		hash, err := s.hasher.Hash(password)
		if err != nil {
			return domain.User{}, err
		}
		cur.PasswordHash = hash
	}
	return s.users.Update(ctx, cur)
}

// List returns users. Administrators see everyone; dispatchers see active technicians only.
func (s *UserService) List(ctx context.Context, actor Actor, f domain.UserFilter) (domain.ListResult[domain.User], error) {
	switch actor.Role {
	case domain.RoleAdmin:
	case domain.RoleDispatcher:
		f.Role = domain.RoleTechnician
		f.ActiveOnly = true
	default:
		return domain.ListResult[domain.User]{}, domain.Forbidden("technicians cannot list users")
	}
	return s.users.List(ctx, f)
}

func (s *UserService) ensureEmailFree(ctx context.Context, email string, selfID int64) error {
	other, err := s.users.GetByEmail(ctx, email)
	switch {
	case err == nil:
		if other.ID != selfID {
			return domain.Conflict("email is already registered")
		}
	case !errors.Is(err, domain.ErrNotFound):
		return err
	}
	return nil
}

// ---------------------------------------------------------------- customers and locations

// CustomerService manages customers and their locations.
type CustomerService struct {
	customers CustomerRepository
	locations LocationRepository
}

// Create adds a customer (managers only).
func (s *CustomerService) Create(ctx context.Context, actor Actor, in domain.Customer) (domain.Customer, error) {
	if err := requireManager(actor); err != nil {
		return domain.Customer{}, err
	}
	if err := domain.ValidateCustomer(in); err != nil {
		return domain.Customer{}, err
	}
	return s.customers.Create(ctx, in)
}

// Update replaces a customer's editable fields (managers only).
func (s *CustomerService) Update(ctx context.Context, actor Actor, id int64, in domain.Customer) (domain.Customer, error) {
	if err := requireManager(actor); err != nil {
		return domain.Customer{}, err
	}
	cur, err := s.customers.GetByID(ctx, id)
	if err != nil {
		return domain.Customer{}, err
	}
	if err := domain.ValidateCustomer(in); err != nil {
		return domain.Customer{}, err
	}
	cur.Name, cur.Email = strings.TrimSpace(in.Name), normalizeEmail(in.Email)
	cur.Phone, cur.Notes = strings.TrimSpace(in.Phone), in.Notes
	return s.customers.Update(ctx, cur)
}

// Get returns one customer (all roles).
func (s *CustomerService) Get(ctx context.Context, id int64) (domain.Customer, error) {
	return s.customers.GetByID(ctx, id)
}

// List returns a page of customers (all roles).
func (s *CustomerService) List(ctx context.Context, f domain.CustomerFilter) (domain.ListResult[domain.Customer], error) {
	return s.customers.List(ctx, f)
}

// CreateLocation adds a service location to a customer (managers only).
func (s *CustomerService) CreateLocation(ctx context.Context, actor Actor, customerID int64, in domain.Location) (domain.Location, error) {
	if err := requireManager(actor); err != nil {
		return domain.Location{}, err
	}
	if _, err := s.customers.GetByID(ctx, customerID); err != nil {
		return domain.Location{}, err
	}
	in.CustomerID = customerID
	if err := domain.ValidateLocation(in); err != nil {
		return domain.Location{}, err
	}
	return s.locations.Create(ctx, in)
}

// ListLocations returns a customer's locations (all roles).
func (s *CustomerService) ListLocations(ctx context.Context, customerID int64) ([]domain.Location, error) {
	if _, err := s.customers.GetByID(ctx, customerID); err != nil {
		return nil, err
	}
	return s.locations.ListByCustomer(ctx, customerID)
}

// ---------------------------------------------------------------- equipment

// EquipmentService manages installed equipment and its maintenance history.
type EquipmentService struct {
	equipment EquipmentRepository
	locations LocationRepository
	orders    WorkOrderRepository
}

// Create registers equipment at a location (managers only).
func (s *EquipmentService) Create(ctx context.Context, actor Actor, in domain.Equipment) (domain.Equipment, error) {
	if err := requireManager(actor); err != nil {
		return domain.Equipment{}, err
	}
	if err := domain.ValidateEquipment(in); err != nil {
		return domain.Equipment{}, err
	}
	if _, err := s.locations.GetByID(ctx, in.LocationID); err != nil {
		return domain.Equipment{}, err
	}
	return s.equipment.Create(ctx, in)
}

// Update replaces equipment fields (managers only).
func (s *EquipmentService) Update(ctx context.Context, actor Actor, id int64, in domain.Equipment) (domain.Equipment, error) {
	if err := requireManager(actor); err != nil {
		return domain.Equipment{}, err
	}
	cur, err := s.equipment.GetByID(ctx, id)
	if err != nil {
		return domain.Equipment{}, err
	}
	if err := domain.ValidateEquipment(in); err != nil {
		return domain.Equipment{}, err
	}
	if in.LocationID != cur.LocationID {
		if _, err := s.locations.GetByID(ctx, in.LocationID); err != nil {
			return domain.Equipment{}, err
		}
	}
	cur.LocationID = in.LocationID
	cur.Name, cur.EquipmentType = strings.TrimSpace(in.Name), strings.TrimSpace(in.EquipmentType)
	cur.Manufacturer, cur.Model = strings.TrimSpace(in.Manufacturer), strings.TrimSpace(in.Model)
	cur.SerialNumber, cur.InstalledOn = strings.TrimSpace(in.SerialNumber), in.InstalledOn
	cur.Notes = in.Notes
	return s.equipment.Update(ctx, cur)
}

// Get returns one piece of equipment (all roles).
func (s *EquipmentService) Get(ctx context.Context, id int64) (domain.Equipment, error) {
	return s.equipment.GetByID(ctx, id)
}

// List returns a page of equipment (all roles).
func (s *EquipmentService) List(ctx context.Context, f domain.EquipmentFilter) (domain.ListResult[domain.Equipment], error) {
	return s.equipment.List(ctx, f)
}

// History returns work orders for one piece of equipment. Technicians see only their own jobs.
func (s *EquipmentService) History(ctx context.Context, actor Actor, id int64, page domain.Page) (domain.ListResult[domain.WorkOrder], error) {
	if _, err := s.equipment.GetByID(ctx, id); err != nil {
		return domain.ListResult[domain.WorkOrder]{}, err
	}
	f := domain.WorkOrderFilter{EquipmentID: &id, Page: page}
	if actor.Role == domain.RoleTechnician {
		uid := actor.UserID
		f.TechnicianID = &uid
	}
	return s.orders.List(ctx, f)
}

// ---------------------------------------------------------------- inventory

// PartService manages parts and stock levels.
type PartService struct {
	parts PartRepository
	now   Clock
}

// Create adds a part with its opening stock (managers only).
func (s *PartService) Create(ctx context.Context, actor Actor, in domain.Part) (domain.Part, error) {
	if err := requireManager(actor); err != nil {
		return domain.Part{}, err
	}
	in.SKU = strings.ToUpper(strings.TrimSpace(in.SKU))
	if err := domain.ValidatePart(in); err != nil {
		return domain.Part{}, err
	}
	return s.parts.Create(ctx, in)
}

// Update changes catalogue fields. Stock is changed only through movements, so StockQty is ignored here.
func (s *PartService) Update(ctx context.Context, actor Actor, id int64, in domain.Part) (domain.Part, error) {
	if err := requireManager(actor); err != nil {
		return domain.Part{}, err
	}
	cur, err := s.parts.GetByID(ctx, id)
	if err != nil {
		return domain.Part{}, err
	}
	in.StockQty = cur.StockQty
	in.SKU = strings.ToUpper(strings.TrimSpace(in.SKU))
	if err := domain.ValidatePart(in); err != nil {
		return domain.Part{}, err
	}
	cur.SKU, cur.Name, cur.Unit = in.SKU, strings.TrimSpace(in.Name), strings.TrimSpace(in.Unit)
	cur.Description, cur.ReorderLevel, cur.UnitCostCents = in.Description, in.ReorderLevel, in.UnitCostCents
	return s.parts.Update(ctx, cur)
}

// Get returns one part (all roles).
func (s *PartService) Get(ctx context.Context, id int64) (domain.Part, error) {
	return s.parts.GetByID(ctx, id)
}

// List returns a page of parts (all roles).
func (s *PartService) List(ctx context.Context, f domain.PartFilter) (domain.ListResult[domain.Part], error) {
	return s.parts.List(ctx, f)
}

// Adjust changes stock by a signed delta, such as a restock or a stocktake correction (managers only).
func (s *PartService) Adjust(ctx context.Context, actor Actor, id int64, delta int, reason string) (domain.Part, error) {
	if err := requireManager(actor); err != nil {
		return domain.Part{}, err
	}
	reason = strings.TrimSpace(reason)
	fe := domain.FieldErrors{}
	if delta == 0 {
		fe["delta"] = "must not be zero"
	}
	if reason == "" {
		fe["reason"] = "is required"
	} else if len(reason) > 300 {
		fe["reason"] = "must be at most 300 characters"
	}
	if len(fe) > 0 {
		return domain.Part{}, &domain.ValidationError{Fields: fe}
	}
	kind := "restock"
	if delta < 0 {
		kind = "adjustment"
	}
	m := domain.StockMovement{PartID: id, Delta: delta, Kind: kind, Reason: reason, ActorID: actor.UserID, CreatedAt: s.now()}
	return s.parts.ApplyMovement(ctx, m, nil)
}

// Movements returns the recent stock history of a part (all roles).
func (s *PartService) Movements(ctx context.Context, id int64) ([]domain.StockMovement, error) {
	if _, err := s.parts.GetByID(ctx, id); err != nil {
		return nil, err
	}
	return s.parts.ListMovements(ctx, id, 100)
}

// ---------------------------------------------------------------- dashboard

// DashboardService produces work order statistics.
type DashboardService struct {
	orders WorkOrderRepository
	now    Clock
}

// Stats returns portfolio-wide figures for managers, and the technician's own figures for technicians.
func (s *DashboardService) Stats(ctx context.Context, actor Actor) (domain.Stats, error) {
	var technicianID *int64
	if actor.Role == domain.RoleTechnician {
		id := actor.UserID
		technicianID = &id
	}
	return s.orders.Stats(ctx, technicianID, s.now())
}
