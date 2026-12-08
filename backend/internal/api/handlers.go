package api

import (
	"net/http"
	"time"

	"github.com/fieldservicepro/backend/internal/domain"
	"github.com/fieldservicepro/backend/internal/service"
)

// ---------------------------------------------------------------- request bodies

type userBody struct {
	Name     string      `json:"name"`
	Email    string      `json:"email"`
	Phone    string      `json:"phone"`
	Role     domain.Role `json:"role"`
	Active   bool        `json:"active"`
	Password string      `json:"password"`
}

func (b userBody) toUser() domain.User {
	return domain.User{Name: b.Name, Email: b.Email, Phone: b.Phone, Role: b.Role, Active: b.Active}
}

type loginBody struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type assignBody struct {
	TechnicianID *int64 `json:"technician_id"`
}

type scheduleBody struct {
	ScheduledAt time.Time `json:"scheduled_at"`
}

type statusBody struct {
	Status domain.Status `json:"status"`
	Note   string        `json:"note"`
}

type partUsageBody struct {
	PartID   int64 `json:"part_id"`
	Quantity int   `json:"quantity"`
}

type adjustBody struct {
	Delta  int    `json:"delta"`
	Reason string `json:"reason"`
}

// ---------------------------------------------------------------- auth and dashboard

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	var body loginBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, s.log, err)
		return
	}
	token, user, err := s.svc.Auth.Login(r.Context(), body.Email, body.Password)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"token": token, "user": user})
}

func (s *server) me(w http.ResponseWriter, r *http.Request, a service.Actor) {
	user, err := s.svc.Users.Me(r.Context(), a)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (s *server) dashboardStats(w http.ResponseWriter, r *http.Request, a service.Actor) {
	stats, err := s.svc.Dashboard.Stats(r.Context(), a)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

// ---------------------------------------------------------------- users

func (s *server) listUsers(w http.ResponseWriter, r *http.Request, a service.Actor) {
	page, err := queryPage(r)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	q := r.URL.Query()
	res, err := s.svc.Users.List(r.Context(), a, domain.UserFilter{
		Search:     q.Get("q"),
		Role:       domain.Role(q.Get("role")),
		ActiveOnly: q.Get("active") == "true",
		Page:       page,
	})
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *server) createUser(w http.ResponseWriter, r *http.Request, a service.Actor) {
	var body userBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, s.log, err)
		return
	}
	user, err := s.svc.Users.Create(r.Context(), a, body.toUser(), body.Password)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	writeJSON(w, http.StatusCreated, user)
}

func (s *server) updateUser(w http.ResponseWriter, r *http.Request, a service.Actor) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	var body userBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, s.log, err)
		return
	}
	user, err := s.svc.Users.Update(r.Context(), a, id, body.toUser(), body.Password)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	writeJSON(w, http.StatusOK, user)
}

// ---------------------------------------------------------------- customers and locations

func (s *server) listCustomers(w http.ResponseWriter, r *http.Request, _ service.Actor) {
	page, err := queryPage(r)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	res, err := s.svc.Customers.List(r.Context(), domain.CustomerFilter{Search: r.URL.Query().Get("q"), Page: page})
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *server) createCustomer(w http.ResponseWriter, r *http.Request, a service.Actor) {
	var body domain.Customer
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, s.log, err)
		return
	}
	c, err := s.svc.Customers.Create(r.Context(), a, body)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (s *server) getCustomer(w http.ResponseWriter, r *http.Request, _ service.Actor) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	c, err := s.svc.Customers.Get(r.Context(), id)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *server) updateCustomer(w http.ResponseWriter, r *http.Request, a service.Actor) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	var body domain.Customer
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, s.log, err)
		return
	}
	c, err := s.svc.Customers.Update(r.Context(), a, id, body)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *server) listLocations(w http.ResponseWriter, r *http.Request, _ service.Actor) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	locs, err := s.svc.Customers.ListLocations(r.Context(), id)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	writeJSON(w, http.StatusOK, locs)
}

func (s *server) createLocation(w http.ResponseWriter, r *http.Request, a service.Actor) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	var body domain.Location
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, s.log, err)
		return
	}
	loc, err := s.svc.Customers.CreateLocation(r.Context(), a, id, body)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	writeJSON(w, http.StatusCreated, loc)
}

// ---------------------------------------------------------------- equipment

func (s *server) listEquipment(w http.ResponseWriter, r *http.Request, _ service.Actor) {
	page, err := queryPage(r)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	locID, err := queryID(r, "location_id")
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	custID, err := queryID(r, "customer_id")
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	res, err := s.svc.Equipment.List(r.Context(), domain.EquipmentFilter{
		Search: r.URL.Query().Get("q"), LocationID: locID, CustomerID: custID, Page: page,
	})
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *server) createEquipment(w http.ResponseWriter, r *http.Request, a service.Actor) {
	var body domain.Equipment
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, s.log, err)
		return
	}
	e, err := s.svc.Equipment.Create(r.Context(), a, body)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	writeJSON(w, http.StatusCreated, e)
}

func (s *server) getEquipment(w http.ResponseWriter, r *http.Request, _ service.Actor) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	e, err := s.svc.Equipment.Get(r.Context(), id)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	writeJSON(w, http.StatusOK, e)
}

func (s *server) updateEquipment(w http.ResponseWriter, r *http.Request, a service.Actor) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	var body domain.Equipment
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, s.log, err)
		return
	}
	e, err := s.svc.Equipment.Update(r.Context(), a, id, body)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	writeJSON(w, http.StatusOK, e)
}

func (s *server) equipmentHistory(w http.ResponseWriter, r *http.Request, a service.Actor) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	page, err := queryPage(r)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	res, err := s.svc.Equipment.History(r.Context(), a, id, page)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// ---------------------------------------------------------------- inventory

func (s *server) listParts(w http.ResponseWriter, r *http.Request, _ service.Actor) {
	page, err := queryPage(r)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	q := r.URL.Query()
	res, err := s.svc.Parts.List(r.Context(), domain.PartFilter{
		Search: q.Get("q"), LowStockOnly: q.Get("low_stock") == "true", Page: page,
	})
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *server) createPart(w http.ResponseWriter, r *http.Request, a service.Actor) {
	var body domain.Part
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, s.log, err)
		return
	}
	p, err := s.svc.Parts.Create(r.Context(), a, body)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *server) getPart(w http.ResponseWriter, r *http.Request, _ service.Actor) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	p, err := s.svc.Parts.Get(r.Context(), id)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *server) updatePart(w http.ResponseWriter, r *http.Request, a service.Actor) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	var body domain.Part
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, s.log, err)
		return
	}
	p, err := s.svc.Parts.Update(r.Context(), a, id, body)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *server) adjustPart(w http.ResponseWriter, r *http.Request, a service.Actor) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	var body adjustBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, s.log, err)
		return
	}
	p, err := s.svc.Parts.Adjust(r.Context(), a, id, body.Delta, body.Reason)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *server) partMovements(w http.ResponseWriter, r *http.Request, _ service.Actor) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	moves, err := s.svc.Parts.Movements(r.Context(), id)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	writeJSON(w, http.StatusOK, moves)
}

// ---------------------------------------------------------------- work orders

func (s *server) listWorkOrders(w http.ResponseWriter, r *http.Request, a service.Actor) {
	page, err := queryPage(r)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	techID, err := queryID(r, "technician_id")
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	custID, err := queryID(r, "customer_id")
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	equipID, err := queryID(r, "equipment_id")
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	q := r.URL.Query()
	res, err := s.svc.WorkOrders.List(r.Context(), a, domain.WorkOrderFilter{
		Search:       q.Get("q"),
		Status:       domain.Status(q.Get("status")),
		Priority:     domain.Priority(q.Get("priority")),
		TechnicianID: techID,
		CustomerID:   custID,
		EquipmentID:  equipID,
		Page:         page,
	})
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *server) createWorkOrder(w http.ResponseWriter, r *http.Request, a service.Actor) {
	var body domain.WorkOrderInput
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, s.log, err)
		return
	}
	wo, err := s.svc.WorkOrders.Create(r.Context(), a, body)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	writeJSON(w, http.StatusCreated, wo)
}

func (s *server) getWorkOrder(w http.ResponseWriter, r *http.Request, a service.Actor) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	wo, err := s.svc.WorkOrders.Get(r.Context(), a, id)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	writeJSON(w, http.StatusOK, wo)
}

func (s *server) assignWorkOrder(w http.ResponseWriter, r *http.Request, a service.Actor) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	var body assignBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, s.log, err)
		return
	}
	wo, err := s.svc.WorkOrders.Assign(r.Context(), a, id, body.TechnicianID)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	writeJSON(w, http.StatusOK, wo)
}

func (s *server) scheduleWorkOrder(w http.ResponseWriter, r *http.Request, a service.Actor) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	var body scheduleBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, s.log, err)
		return
	}
	wo, err := s.svc.WorkOrders.Schedule(r.Context(), a, id, body.ScheduledAt)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	writeJSON(w, http.StatusOK, wo)
}

func (s *server) transitionWorkOrder(w http.ResponseWriter, r *http.Request, a service.Actor) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	var body statusBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, s.log, err)
		return
	}
	wo, err := s.svc.WorkOrders.Transition(r.Context(), a, id, body.Status, body.Note)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	writeJSON(w, http.StatusOK, wo)
}

func (s *server) completeWorkOrder(w http.ResponseWriter, r *http.Request, a service.Actor) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	var body domain.ReportInput
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, s.log, err)
		return
	}
	wo, err := s.svc.WorkOrders.Complete(r.Context(), a, id, body)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	writeJSON(w, http.StatusOK, wo)
}

func (s *server) getReport(w http.ResponseWriter, r *http.Request, a service.Actor) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	rep, err := s.svc.WorkOrders.Report(r.Context(), a, id)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (s *server) recordParts(w http.ResponseWriter, r *http.Request, a service.Actor) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	var body partUsageBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, s.log, err)
		return
	}
	part, err := s.svc.WorkOrders.RecordPartUsage(r.Context(), a, id, body.PartID, body.Quantity)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	writeJSON(w, http.StatusOK, part)
}

func (s *server) getEvents(w http.ResponseWriter, r *http.Request, a service.Actor) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	events, err := s.svc.WorkOrders.Events(r.Context(), a, id)
	if err != nil {
		writeError(w, s.log, err)
		return
	}
	writeJSON(w, http.StatusOK, events)
}
