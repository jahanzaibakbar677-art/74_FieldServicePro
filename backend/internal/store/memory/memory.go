// Package memory implements the service repositories in process memory. It backs the
// automated tests and lets the API run without a database (STORE_DRIVER=memory).
package memory

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/fieldservicepro/backend/internal/domain"
	"github.com/fieldservicepro/backend/internal/service"
)

type state struct {
	mu        sync.Mutex
	seq       int64
	woSeq     int64
	users     map[int64]domain.User
	customers map[int64]domain.Customer
	locations map[int64]domain.Location
	equipment map[int64]domain.Equipment
	parts     map[int64]domain.Part
	movements []domain.StockMovement
	orders    map[int64]domain.WorkOrder
	reports   map[int64]domain.ServiceReport
	events    []domain.Event
}

func (st *state) nextID() int64 {
	st.seq++
	return st.seq
}

// Store holds the in-memory data set. Safe for concurrent use.
type Store struct {
	st *state
}

// New returns an empty store.
func New() *Store {
	return &Store{st: &state{
		users:     map[int64]domain.User{},
		customers: map[int64]domain.Customer{},
		locations: map[int64]domain.Location{},
		equipment: map[int64]domain.Equipment{},
		parts:     map[int64]domain.Part{},
		orders:    map[int64]domain.WorkOrder{},
		reports:   map[int64]domain.ServiceReport{},
	}}
}

// Repositories returns the repository set backed by this store.
func (s *Store) Repositories() service.Repositories {
	return service.Repositories{
		Users:      &usersRepo{s.st},
		Customers:  &customersRepo{s.st},
		Locations:  &locationsRepo{s.st},
		Equipment:  &equipmentRepo{s.st},
		Parts:      &partsRepo{s.st},
		WorkOrders: &ordersRepo{s.st},
	}
}

func notFound(what string) error { return domain.NotFound(what) }

func containsFold(haystack, needle string) bool {
	needle = strings.TrimSpace(needle)
	if needle == "" {
		return true
	}
	return strings.Contains(strings.ToLower(haystack), strings.ToLower(needle))
}

// paginate sorts nothing; callers sort first. It returns the requested window.
func paginate[T any](items []T, page domain.Page) domain.ListResult[T] {
	p := page.Normalized()
	if items == nil {
		items = []T{}
	}
	total := len(items)
	start := p.Offset()
	if start > total {
		start = total
	}
	end := start + p.Size
	if end > total {
		end = total
	}
	return domain.ListResult[T]{Items: items[start:end], Total: total, Page: p.Number, PageSize: p.Size}
}

// ---------------------------------------------------------------- users

type usersRepo struct{ st *state }

func (r *usersRepo) emailTaken(email string, exceptID int64) bool {
	for _, u := range r.st.users {
		if u.Email == email && u.ID != exceptID {
			return true
		}
	}
	return false
}

func (r *usersRepo) Create(_ context.Context, u domain.User) (domain.User, error) {
	r.st.mu.Lock()
	defer r.st.mu.Unlock()
	if r.emailTaken(u.Email, 0) {
		return domain.User{}, domain.Conflict("email is already registered")
	}
	u.ID = r.st.nextID()
	u.CreatedAt = time.Now().UTC()
	r.st.users[u.ID] = u
	return u, nil
}

func (r *usersRepo) Update(_ context.Context, u domain.User) (domain.User, error) {
	r.st.mu.Lock()
	defer r.st.mu.Unlock()
	if _, ok := r.st.users[u.ID]; !ok {
		return domain.User{}, notFound("user")
	}
	if r.emailTaken(u.Email, u.ID) {
		return domain.User{}, domain.Conflict("email is already registered")
	}
	r.st.users[u.ID] = u
	return u, nil
}

func (r *usersRepo) GetByID(_ context.Context, id int64) (domain.User, error) {
	r.st.mu.Lock()
	defer r.st.mu.Unlock()
	u, ok := r.st.users[id]
	if !ok {
		return domain.User{}, notFound("user")
	}
	return u, nil
}

func (r *usersRepo) GetByEmail(_ context.Context, email string) (domain.User, error) {
	r.st.mu.Lock()
	defer r.st.mu.Unlock()
	for _, u := range r.st.users {
		if u.Email == email {
			return u, nil
		}
	}
	return domain.User{}, notFound("user")
}

func (r *usersRepo) List(_ context.Context, f domain.UserFilter) (domain.ListResult[domain.User], error) {
	r.st.mu.Lock()
	defer r.st.mu.Unlock()
	var out []domain.User
	for _, u := range r.st.users {
		if f.Role != "" && u.Role != f.Role {
			continue
		}
		if f.ActiveOnly && !u.Active {
			continue
		}
		if !containsFold(u.Name, f.Search) && !containsFold(u.Email, f.Search) {
			continue
		}
		out = append(out, u)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return paginate(out, f.Page), nil
}

// ---------------------------------------------------------------- customers

type customersRepo struct{ st *state }

func (r *customersRepo) Create(_ context.Context, c domain.Customer) (domain.Customer, error) {
	r.st.mu.Lock()
	defer r.st.mu.Unlock()
	now := time.Now().UTC()
	c.ID, c.CreatedAt, c.UpdatedAt = r.st.nextID(), now, now
	r.st.customers[c.ID] = c
	return c, nil
}

func (r *customersRepo) Update(_ context.Context, c domain.Customer) (domain.Customer, error) {
	r.st.mu.Lock()
	defer r.st.mu.Unlock()
	cur, ok := r.st.customers[c.ID]
	if !ok {
		return domain.Customer{}, notFound("customer")
	}
	c.CreatedAt, c.UpdatedAt = cur.CreatedAt, time.Now().UTC()
	r.st.customers[c.ID] = c
	return c, nil
}

func (r *customersRepo) GetByID(_ context.Context, id int64) (domain.Customer, error) {
	r.st.mu.Lock()
	defer r.st.mu.Unlock()
	c, ok := r.st.customers[id]
	if !ok {
		return domain.Customer{}, notFound("customer")
	}
	return c, nil
}

func (r *customersRepo) List(_ context.Context, f domain.CustomerFilter) (domain.ListResult[domain.Customer], error) {
	r.st.mu.Lock()
	defer r.st.mu.Unlock()
	var out []domain.Customer
	for _, c := range r.st.customers {
		if containsFold(c.Name, f.Search) || containsFold(c.Email, f.Search) || containsFold(c.Phone, f.Search) {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return paginate(out, f.Page), nil
}

// ---------------------------------------------------------------- locations

type locationsRepo struct{ st *state }

func (r *locationsRepo) view(l domain.Location) domain.Location {
	if c, ok := r.st.customers[l.CustomerID]; ok {
		l.CustomerName = c.Name
	}
	return l
}

func (r *locationsRepo) Create(_ context.Context, l domain.Location) (domain.Location, error) {
	r.st.mu.Lock()
	defer r.st.mu.Unlock()
	l.ID, l.CreatedAt = r.st.nextID(), time.Now().UTC()
	r.st.locations[l.ID] = l
	return r.view(l), nil
}

func (r *locationsRepo) GetByID(_ context.Context, id int64) (domain.Location, error) {
	r.st.mu.Lock()
	defer r.st.mu.Unlock()
	l, ok := r.st.locations[id]
	if !ok {
		return domain.Location{}, notFound("location")
	}
	return r.view(l), nil
}

func (r *locationsRepo) ListByCustomer(_ context.Context, customerID int64) ([]domain.Location, error) {
	r.st.mu.Lock()
	defer r.st.mu.Unlock()
	out := []domain.Location{}
	for _, l := range r.st.locations {
		if l.CustomerID == customerID {
			out = append(out, r.view(l))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// ---------------------------------------------------------------- equipment

type equipmentRepo struct{ st *state }

func (r *equipmentRepo) view(e domain.Equipment) domain.Equipment {
	if loc, ok := r.st.locations[e.LocationID]; ok {
		e.LocationName, e.CustomerID = loc.Name, loc.CustomerID
		if c, ok := r.st.customers[loc.CustomerID]; ok {
			e.CustomerName = c.Name
		}
	}
	return e
}

func (r *equipmentRepo) serialTaken(serial string, exceptID int64) bool {
	for _, e := range r.st.equipment {
		if strings.EqualFold(e.SerialNumber, serial) && e.ID != exceptID {
			return true
		}
	}
	return false
}

func (r *equipmentRepo) Create(_ context.Context, e domain.Equipment) (domain.Equipment, error) {
	r.st.mu.Lock()
	defer r.st.mu.Unlock()
	if r.serialTaken(e.SerialNumber, 0) {
		return domain.Equipment{}, domain.Conflict("serial number is already registered")
	}
	e.ID, e.CreatedAt = r.st.nextID(), time.Now().UTC()
	r.st.equipment[e.ID] = e
	return r.view(e), nil
}

func (r *equipmentRepo) Update(_ context.Context, e domain.Equipment) (domain.Equipment, error) {
	r.st.mu.Lock()
	defer r.st.mu.Unlock()
	cur, ok := r.st.equipment[e.ID]
	if !ok {
		return domain.Equipment{}, notFound("equipment")
	}
	if r.serialTaken(e.SerialNumber, e.ID) {
		return domain.Equipment{}, domain.Conflict("serial number is already registered")
	}
	e.CreatedAt = cur.CreatedAt
	r.st.equipment[e.ID] = e
	return r.view(e), nil
}

func (r *equipmentRepo) GetByID(_ context.Context, id int64) (domain.Equipment, error) {
	r.st.mu.Lock()
	defer r.st.mu.Unlock()
	e, ok := r.st.equipment[id]
	if !ok {
		return domain.Equipment{}, notFound("equipment")
	}
	return r.view(e), nil
}

func (r *equipmentRepo) List(_ context.Context, f domain.EquipmentFilter) (domain.ListResult[domain.Equipment], error) {
	r.st.mu.Lock()
	defer r.st.mu.Unlock()
	var out []domain.Equipment
	for _, e := range r.st.equipment {
		v := r.view(e)
		if f.LocationID != nil && v.LocationID != *f.LocationID {
			continue
		}
		if f.CustomerID != nil && v.CustomerID != *f.CustomerID {
			continue
		}
		if !containsFold(v.Name, f.Search) && !containsFold(v.SerialNumber, f.Search) &&
			!containsFold(v.Manufacturer, f.Search) && !containsFold(v.Model, f.Search) {
			continue
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return paginate(out, f.Page), nil
}

// ---------------------------------------------------------------- parts

type partsRepo struct{ st *state }

func (r *partsRepo) skuTaken(sku string, exceptID int64) bool {
	for _, p := range r.st.parts {
		if p.SKU == sku && p.ID != exceptID {
			return true
		}
	}
	return false
}

func (r *partsRepo) Create(_ context.Context, p domain.Part) (domain.Part, error) {
	r.st.mu.Lock()
	defer r.st.mu.Unlock()
	if r.skuTaken(p.SKU, 0) {
		return domain.Part{}, domain.Conflict("SKU already exists")
	}
	now := time.Now().UTC()
	p.ID, p.CreatedAt, p.UpdatedAt = r.st.nextID(), now, now
	p.LowStock = domain.LowStock(p)
	r.st.parts[p.ID] = p
	return p, nil
}

func (r *partsRepo) Update(_ context.Context, p domain.Part) (domain.Part, error) {
	r.st.mu.Lock()
	defer r.st.mu.Unlock()
	cur, ok := r.st.parts[p.ID]
	if !ok {
		return domain.Part{}, notFound("part")
	}
	if r.skuTaken(p.SKU, p.ID) {
		return domain.Part{}, domain.Conflict("SKU already exists")
	}
	p.CreatedAt, p.UpdatedAt, p.StockQty = cur.CreatedAt, time.Now().UTC(), cur.StockQty
	p.LowStock = domain.LowStock(p)
	r.st.parts[p.ID] = p
	return p, nil
}

func (r *partsRepo) GetByID(_ context.Context, id int64) (domain.Part, error) {
	r.st.mu.Lock()
	defer r.st.mu.Unlock()
	p, ok := r.st.parts[id]
	if !ok {
		return domain.Part{}, notFound("part")
	}
	p.LowStock = domain.LowStock(p)
	return p, nil
}

func (r *partsRepo) List(_ context.Context, f domain.PartFilter) (domain.ListResult[domain.Part], error) {
	r.st.mu.Lock()
	defer r.st.mu.Unlock()
	var out []domain.Part
	for _, p := range r.st.parts {
		p.LowStock = domain.LowStock(p)
		if f.LowStockOnly && !p.LowStock {
			continue
		}
		if !containsFold(p.Name, f.Search) && !containsFold(p.SKU, f.Search) {
			continue
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return paginate(out, f.Page), nil
}

func (r *partsRepo) ApplyMovement(_ context.Context, m domain.StockMovement, ev *domain.Event) (domain.Part, error) {
	r.st.mu.Lock()
	defer r.st.mu.Unlock()
	p, ok := r.st.parts[m.PartID]
	if !ok {
		return domain.Part{}, notFound("part")
	}
	if p.StockQty+m.Delta < 0 {
		return domain.Part{}, domain.Conflict(fmt.Sprintf("insufficient stock: %d available", p.StockQty))
	}
	p.StockQty += m.Delta
	p.UpdatedAt = time.Now().UTC()
	p.LowStock = domain.LowStock(p)
	r.st.parts[p.ID] = p
	m.ID = r.st.nextID()
	r.st.movements = append(r.st.movements, m)
	if ev != nil {
		e := *ev
		e.ID = r.st.nextID()
		r.st.events = append(r.st.events, e)
	}
	return p, nil
}

func (r *partsRepo) ListMovements(_ context.Context, partID int64, limit int) ([]domain.StockMovement, error) {
	r.st.mu.Lock()
	defer r.st.mu.Unlock()
	out := []domain.StockMovement{}
	for i := len(r.st.movements) - 1; i >= 0 && len(out) < limit; i-- {
		if r.st.movements[i].PartID == partID {
			out = append(out, r.st.movements[i])
		}
	}
	return out, nil
}

// ---------------------------------------------------------------- work orders

type ordersRepo struct{ st *state }

// view fills the joined display names of a work order.
func (r *ordersRepo) view(wo domain.WorkOrder) domain.WorkOrder {
	if c, ok := r.st.customers[wo.CustomerID]; ok {
		wo.CustomerName = c.Name
	}
	if l, ok := r.st.locations[wo.LocationID]; ok {
		wo.LocationName = l.Name
	}
	if wo.EquipmentID != nil {
		if e, ok := r.st.equipment[*wo.EquipmentID]; ok {
			wo.EquipmentName = e.Name
		}
	}
	if wo.TechnicianID != nil {
		if t, ok := r.st.users[*wo.TechnicianID]; ok {
			wo.TechnicianName = t.Name
		}
	}
	return wo
}

func (r *ordersRepo) Create(_ context.Context, wo domain.WorkOrder, ev domain.Event) (domain.WorkOrder, error) {
	r.st.mu.Lock()
	defer r.st.mu.Unlock()
	r.st.woSeq++
	wo.ID = r.st.nextID()
	wo.Number = fmt.Sprintf("WO-%06d", r.st.woSeq)
	r.st.orders[wo.ID] = wo
	ev.ID, ev.WorkOrderID = r.st.nextID(), wo.ID
	r.st.events = append(r.st.events, ev)
	return r.view(wo), nil
}

func (r *ordersRepo) GetByID(_ context.Context, id int64) (domain.WorkOrder, error) {
	r.st.mu.Lock()
	defer r.st.mu.Unlock()
	wo, ok := r.st.orders[id]
	if !ok {
		return domain.WorkOrder{}, notFound("work order")
	}
	return r.view(wo), nil
}

func (r *ordersRepo) Save(_ context.Context, wo domain.WorkOrder, report *domain.ServiceReport, ev domain.Event) (domain.WorkOrder, error) {
	r.st.mu.Lock()
	defer r.st.mu.Unlock()
	cur, ok := r.st.orders[wo.ID]
	if !ok {
		return domain.WorkOrder{}, notFound("work order")
	}
	cur.Status, cur.TechnicianID, cur.ScheduledAt = wo.Status, wo.TechnicianID, wo.ScheduledAt
	cur.CompletedAt, cur.UpdatedAt = wo.CompletedAt, wo.UpdatedAt
	r.st.orders[cur.ID] = cur
	if report != nil {
		rep := *report
		rep.ID = r.st.nextID()
		rep.WorkOrderID = cur.ID
		r.st.reports[cur.ID] = rep
	}
	ev.ID, ev.WorkOrderID = r.st.nextID(), cur.ID
	r.st.events = append(r.st.events, ev)
	return r.view(cur), nil
}

func (r *ordersRepo) List(_ context.Context, f domain.WorkOrderFilter) (domain.ListResult[domain.WorkOrder], error) {
	r.st.mu.Lock()
	defer r.st.mu.Unlock()
	var out []domain.WorkOrder
	for _, raw := range r.st.orders {
		wo := r.view(raw)
		if f.Status != "" && wo.Status != f.Status {
			continue
		}
		if f.Priority != "" && wo.Priority != f.Priority {
			continue
		}
		if f.TechnicianID != nil && (wo.TechnicianID == nil || *wo.TechnicianID != *f.TechnicianID) {
			continue
		}
		if f.CustomerID != nil && wo.CustomerID != *f.CustomerID {
			continue
		}
		if f.EquipmentID != nil && (wo.EquipmentID == nil || *wo.EquipmentID != *f.EquipmentID) {
			continue
		}
		if !containsFold(wo.Number, f.Search) && !containsFold(wo.Title, f.Search) && !containsFold(wo.CustomerName, f.Search) {
			continue
		}
		out = append(out, wo)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return paginate(out, f.Page), nil
}

func (r *ordersRepo) Report(_ context.Context, workOrderID int64) (domain.ServiceReport, error) {
	r.st.mu.Lock()
	defer r.st.mu.Unlock()
	rep, ok := r.st.reports[workOrderID]
	if !ok {
		return domain.ServiceReport{}, notFound("service report")
	}
	return rep, nil
}

func (r *ordersRepo) Events(_ context.Context, workOrderID int64) ([]domain.Event, error) {
	r.st.mu.Lock()
	defer r.st.mu.Unlock()
	out := []domain.Event{}
	for _, e := range r.st.events {
		if e.WorkOrderID != workOrderID {
			continue
		}
		if u, ok := r.st.users[e.ActorID]; ok {
			e.ActorName = u.Name
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *ordersRepo) Stats(_ context.Context, technicianID *int64, now time.Time) (domain.Stats, error) {
	r.st.mu.Lock()
	defer r.st.mu.Unlock()
	st := domain.Stats{ByStatus: map[domain.Status]int{}, ByPriority: map[domain.Priority]int{}}
	load := map[int64]int{}
	for _, wo := range r.st.orders {
		if technicianID != nil && (wo.TechnicianID == nil || *wo.TechnicianID != *technicianID) {
			continue
		}
		st.Total++
		st.ByStatus[wo.Status]++
		st.ByPriority[wo.Priority]++
		if domain.IsOpen(wo.Status) {
			st.Open++
			if wo.TechnicianID == nil {
				st.Unassigned++
			} else {
				load[*wo.TechnicianID]++
			}
		}
		if domain.IsOverdue(wo, now) {
			st.Overdue++
		}
	}
	for id, n := range load {
		name := ""
		if u, ok := r.st.users[id]; ok {
			name = u.Name
		}
		st.Technicians = append(st.Technicians, domain.TechnicianLoad{TechnicianID: id, Name: name, Open: n})
	}
	sort.Slice(st.Technicians, func(i, j int) bool {
		if st.Technicians[i].Open != st.Technicians[j].Open {
			return st.Technicians[i].Open > st.Technicians[j].Open
		}
		return st.Technicians[i].Name < st.Technicians[j].Name
	})
	return st, nil
}
