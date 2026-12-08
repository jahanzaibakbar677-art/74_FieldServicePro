package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/fieldservicepro/backend/internal/domain"
)

// WorkOrderService owns the work order workflow: creation, assignment, scheduling,
// status changes, parts usage and completion with a service report.
//
// Workflow:  new -> scheduled -> in_progress -> completed
//
//	(on_hold can pause a scheduled or in-progress job; cancelled ends an open job)
type WorkOrderService struct {
	orders    WorkOrderRepository
	customers CustomerRepository
	locations LocationRepository
	equipment EquipmentRepository
	users     UserRepository
	parts     PartRepository
	now       Clock
}

// Create raises a new work order (managers only).
func (s *WorkOrderService) Create(ctx context.Context, actor Actor, in domain.WorkOrderInput) (domain.WorkOrder, error) {
	if err := requireManager(actor); err != nil {
		return domain.WorkOrder{}, err
	}
	if err := domain.ValidateWorkOrderInput(in); err != nil {
		return domain.WorkOrder{}, err
	}
	if _, err := s.customers.GetByID(ctx, in.CustomerID); err != nil {
		return domain.WorkOrder{}, err
	}
	loc, err := s.locations.GetByID(ctx, in.LocationID)
	if err != nil {
		return domain.WorkOrder{}, err
	}
	if loc.CustomerID != in.CustomerID {
		return domain.WorkOrder{}, domain.FieldError("location_id", "does not belong to the selected customer")
	}
	if in.EquipmentID != nil {
		eq, err := s.equipment.GetByID(ctx, *in.EquipmentID)
		if err != nil {
			return domain.WorkOrder{}, err
		}
		if eq.LocationID != in.LocationID {
			return domain.WorkOrder{}, domain.FieldError("equipment_id", "is not installed at the selected location")
		}
	}
	if in.TechnicianID != nil {
		if err := s.checkTechnician(ctx, *in.TechnicianID); err != nil {
			return domain.WorkOrder{}, err
		}
	}
	if in.ScheduledAt != nil && in.TechnicianID == nil {
		return domain.WorkOrder{}, domain.FieldError("scheduled_at", "requires an assigned technician")
	}

	now := s.now()
	wo := domain.WorkOrder{
		Title:        strings.TrimSpace(in.Title),
		Description:  strings.TrimSpace(in.Description),
		CustomerID:   in.CustomerID,
		LocationID:   in.LocationID,
		EquipmentID:  in.EquipmentID,
		Type:         in.Type,
		Priority:     in.Priority,
		Status:       domain.StatusNew,
		DeadlineAt:   in.DeadlineAt,
		ScheduledAt:  in.ScheduledAt,
		TechnicianID: in.TechnicianID,
		CreatedBy:    actor.UserID,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if wo.TechnicianID != nil && wo.ScheduledAt != nil {
		wo.Status = domain.StatusScheduled
	}
	ev := domain.Event{
		ActorID:   actor.UserID,
		Action:    "created",
		Detail:    fmt.Sprintf("%s job created with %s priority", in.Type, in.Priority),
		CreatedAt: now,
	}
	created, err := s.orders.Create(ctx, wo, ev)
	if err != nil {
		return domain.WorkOrder{}, err
	}
	s.decorate(&created)
	return created, nil
}

// List returns a page of work orders. Technicians are limited to jobs assigned to them.
func (s *WorkOrderService) List(ctx context.Context, actor Actor, f domain.WorkOrderFilter) (domain.ListResult[domain.WorkOrder], error) {
	if actor.Role == domain.RoleTechnician {
		uid := actor.UserID
		f.TechnicianID = &uid
	}
	res, err := s.orders.List(ctx, f)
	if err != nil {
		return res, err
	}
	for i := range res.Items {
		s.decorate(&res.Items[i])
	}
	return res, nil
}

// Get returns one work order the caller is allowed to see.
func (s *WorkOrderService) Get(ctx context.Context, actor Actor, id int64) (domain.WorkOrder, error) {
	wo, err := s.loadForAccess(ctx, actor, id)
	if err != nil {
		return domain.WorkOrder{}, err
	}
	s.decorate(&wo)
	return wo, nil
}

// Events returns the job history of a visible work order.
func (s *WorkOrderService) Events(ctx context.Context, actor Actor, id int64) ([]domain.Event, error) {
	if _, err := s.loadForAccess(ctx, actor, id); err != nil {
		return nil, err
	}
	return s.orders.Events(ctx, id)
}

// Report returns the service report of a visible work order.
func (s *WorkOrderService) Report(ctx context.Context, actor Actor, id int64) (domain.ServiceReport, error) {
	if _, err := s.loadForAccess(ctx, actor, id); err != nil {
		return domain.ServiceReport{}, err
	}
	return s.orders.Report(ctx, id)
}

// Assign sets or clears the technician. Managers only; closed or in-progress jobs cannot be reassigned.
func (s *WorkOrderService) Assign(ctx context.Context, actor Actor, id int64, technicianID *int64) (domain.WorkOrder, error) {
	if err := requireManager(actor); err != nil {
		return domain.WorkOrder{}, err
	}
	wo, err := s.orders.GetByID(ctx, id)
	if err != nil {
		return domain.WorkOrder{}, err
	}
	if !domain.IsOpen(wo.Status) {
		return domain.WorkOrder{}, domain.Conflict("closed work orders cannot be reassigned")
	}
	if wo.Status == domain.StatusInProgress {
		return domain.WorkOrder{}, domain.Conflict("a job in progress cannot be reassigned")
	}
	detail := "Technician unassigned"
	if technicianID != nil {
		if err := s.checkTechnician(ctx, *technicianID); err != nil {
			return domain.WorkOrder{}, err
		}
		tech, err := s.users.GetByID(ctx, *technicianID)
		if err != nil {
			return domain.WorkOrder{}, err
		}
		detail = "Assigned to " + tech.Name
	}
	now := s.now()
	wo.TechnicianID = technicianID
	if technicianID == nil {
		wo.ScheduledAt = nil
		wo.Status = domain.StatusNew
	}
	wo.UpdatedAt = now
	ev := domain.Event{ActorID: actor.UserID, Action: "assigned", Detail: detail, CreatedAt: now}
	saved, err := s.orders.Save(ctx, wo, nil, ev)
	if err != nil {
		return domain.WorkOrder{}, err
	}
	s.decorate(&saved)
	return saved, nil
}

// Schedule sets the planned start time of an assigned job (managers only).
func (s *WorkOrderService) Schedule(ctx context.Context, actor Actor, id int64, at time.Time) (domain.WorkOrder, error) {
	if err := requireManager(actor); err != nil {
		return domain.WorkOrder{}, err
	}
	wo, err := s.orders.GetByID(ctx, id)
	if err != nil {
		return domain.WorkOrder{}, err
	}
	if wo.Status != domain.StatusNew && wo.Status != domain.StatusScheduled {
		return domain.WorkOrder{}, domain.Conflict("only new or scheduled jobs can be scheduled")
	}
	if wo.TechnicianID == nil {
		return domain.WorkOrder{}, domain.FieldError("technician_id", "assign a technician before scheduling")
	}
	if at.IsZero() {
		return domain.WorkOrder{}, domain.FieldError("scheduled_at", "is required")
	}
	now := s.now()
	wo.ScheduledAt = &at
	wo.Status = domain.StatusScheduled
	wo.UpdatedAt = now
	ev := domain.Event{
		ActorID:   actor.UserID,
		Action:    "scheduled",
		Detail:    "Planned for " + at.UTC().Format("2006-01-02 15:04 MST"),
		CreatedAt: now,
	}
	saved, err := s.orders.Save(ctx, wo, nil, ev)
	if err != nil {
		return domain.WorkOrder{}, err
	}
	s.decorate(&saved)
	return saved, nil
}

// Transition moves a job between the generic statuses (on_hold, in_progress, cancelled).
// Technicians may only start or pause their own jobs. Scheduling and completion have their own actions.
func (s *WorkOrderService) Transition(ctx context.Context, actor Actor, id int64, to domain.Status, note string) (domain.WorkOrder, error) {
	wo, err := s.loadForAccess(ctx, actor, id)
	if err != nil {
		return domain.WorkOrder{}, err
	}
	if !to.Valid() {
		return domain.WorkOrder{}, domain.FieldError("status", "is not a valid option")
	}
	switch to {
	case domain.StatusScheduled:
		return domain.WorkOrder{}, domain.Conflict("use the schedule action to schedule a work order")
	case domain.StatusCompleted:
		return domain.WorkOrder{}, domain.Conflict("use the complete action and submit a service report")
	}
	if !domain.CanTransition(wo.Status, to) {
		return domain.WorkOrder{}, domain.Conflict(fmt.Sprintf("cannot move a %s job to %s", wo.Status, to))
	}
	if actor.Role == domain.RoleTechnician && to != domain.StatusInProgress && to != domain.StatusOnHold {
		return domain.WorkOrder{}, domain.Forbidden("technicians can only start or pause jobs")
	}
	if to == domain.StatusInProgress && wo.TechnicianID == nil {
		return domain.WorkOrder{}, domain.Conflict("assign a technician before starting the job")
	}
	now := s.now()
	detail := fmt.Sprintf("%s -> %s", wo.Status, to)
	if note = strings.TrimSpace(note); note != "" {
		detail += ": " + note
	}
	wo.Status = to
	wo.UpdatedAt = now
	ev := domain.Event{ActorID: actor.UserID, Action: "status_changed", Detail: detail, CreatedAt: now}
	saved, err := s.orders.Save(ctx, wo, nil, ev)
	if err != nil {
		return domain.WorkOrder{}, err
	}
	s.decorate(&saved)
	return saved, nil
}

// Complete closes an in-progress job with a service report.
func (s *WorkOrderService) Complete(ctx context.Context, actor Actor, id int64, in domain.ReportInput) (domain.WorkOrder, error) {
	wo, err := s.loadForAccess(ctx, actor, id)
	if err != nil {
		return domain.WorkOrder{}, err
	}
	if wo.Status != domain.StatusInProgress {
		return domain.WorkOrder{}, domain.Conflict("only jobs in progress can be completed")
	}
	if wo.TechnicianID == nil {
		return domain.WorkOrder{}, domain.Conflict("job has no assigned technician")
	}
	if err := domain.ValidateReport(in); err != nil {
		return domain.WorkOrder{}, err
	}
	now := s.now()
	wo.Status = domain.StatusCompleted
	wo.CompletedAt = &now
	wo.UpdatedAt = now
	report := domain.ServiceReport{
		WorkOrderID:  id,
		TechnicianID: *wo.TechnicianID,
		Summary:      strings.TrimSpace(in.Summary),
		Findings:     strings.TrimSpace(in.Findings),
		Resolution:   strings.TrimSpace(in.Resolution),
		LaborMinutes: in.LaborMinutes,
		SubmittedAt:  now,
	}
	ev := domain.Event{ActorID: actor.UserID, Action: "completed", Detail: "Service report submitted", CreatedAt: now}
	saved, err := s.orders.Save(ctx, wo, &report, ev)
	if err != nil {
		return domain.WorkOrder{}, err
	}
	s.decorate(&saved)
	return saved, nil
}

// RecordPartUsage consumes stock for an in-progress job. Stock and history change atomically.
func (s *WorkOrderService) RecordPartUsage(ctx context.Context, actor Actor, id, partID int64, quantity int) (domain.Part, error) {
	wo, err := s.loadForAccess(ctx, actor, id)
	if err != nil {
		return domain.Part{}, err
	}
	if wo.Status != domain.StatusInProgress {
		return domain.Part{}, domain.Conflict("parts can only be recorded while the job is in progress")
	}
	if quantity < 1 || quantity > 10000 {
		return domain.Part{}, domain.FieldError("quantity", "must be between 1 and 10000")
	}
	part, err := s.parts.GetByID(ctx, partID)
	if err != nil {
		return domain.Part{}, err
	}
	now := s.now()
	m := domain.StockMovement{
		PartID:      partID,
		Delta:       -quantity,
		Kind:        "usage",
		Reason:      "Used on " + wo.Number,
		WorkOrderID: &id,
		ActorID:     actor.UserID,
		CreatedAt:   now,
	}
	ev := domain.Event{
		WorkOrderID: id,
		ActorID:     actor.UserID,
		Action:      "parts_used",
		Detail:      fmt.Sprintf("%d x %s (%s)", quantity, part.Name, part.SKU),
		CreatedAt:   now,
	}
	return s.parts.ApplyMovement(ctx, m, &ev)
}

// loadForAccess fetches a work order and enforces technician scoping. Technicians get
// "not found" for jobs that are not theirs, so the existence of other jobs is not revealed.
func (s *WorkOrderService) loadForAccess(ctx context.Context, actor Actor, id int64) (domain.WorkOrder, error) {
	wo, err := s.orders.GetByID(ctx, id)
	if err != nil {
		return domain.WorkOrder{}, err
	}
	if actor.Role == domain.RoleTechnician && (wo.TechnicianID == nil || *wo.TechnicianID != actor.UserID) {
		return domain.WorkOrder{}, domain.NotFound(fmt.Sprintf("work order %d", id))
	}
	return wo, nil
}

func (s *WorkOrderService) checkTechnician(ctx context.Context, userID int64) error {
	u, err := s.users.GetByID(ctx, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.FieldError("technician_id", "does not exist")
		}
		return err
	}
	if u.Role != domain.RoleTechnician || !u.Active {
		return domain.FieldError("technician_id", "must be an active technician")
	}
	return nil
}

func (s *WorkOrderService) decorate(wo *domain.WorkOrder) {
	wo.Overdue = domain.IsOverdue(*wo, s.now())
}
