package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/fieldservicepro/backend/internal/auth"
	"github.com/fieldservicepro/backend/internal/domain"
	"github.com/fieldservicepro/backend/internal/service"
	"github.com/fieldservicepro/backend/internal/store/memory"
)

var fixedNow = time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

type fixture struct {
	ctx        context.Context
	svc        *service.Services
	repos      service.Repositories
	admin      service.Actor
	dispatcher service.Actor
	techA      service.Actor
	techB      service.Actor
	customerID int64
	locationID int64
	equipID    int64
	partID     int64
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	repos := memory.New().Repositories()
	hasher := auth.NewHasher(1000)
	signer, err := auth.NewSigner("test-signing-secret-0123456789", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	svc := service.NewServices(repos, hasher, signer, func() time.Time { return fixedNow })

	hash, _ := hasher.Hash("Password123!")
	admin, err := repos.Users.Create(ctx, domain.User{Name: "Root", Email: "root@test.example", Role: domain.RoleAdmin, Active: true, PasswordHash: hash})
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{ctx: ctx, svc: svc, repos: repos}
	f.admin = service.Actor{UserID: admin.ID, Name: admin.Name, Role: admin.Role}

	disp, err := svc.Users.Create(ctx, f.admin, domain.User{Name: "Disp", Email: "disp@test.example", Role: domain.RoleDispatcher}, "Password123!")
	if err != nil {
		t.Fatal(err)
	}
	f.dispatcher = service.Actor{UserID: disp.ID, Name: disp.Name, Role: disp.Role}
	ta, err := svc.Users.Create(ctx, f.admin, domain.User{Name: "Tech A", Email: "a@test.example", Role: domain.RoleTechnician}, "Password123!")
	if err != nil {
		t.Fatal(err)
	}
	f.techA = service.Actor{UserID: ta.ID, Name: ta.Name, Role: ta.Role}
	tb, err := svc.Users.Create(ctx, f.admin, domain.User{Name: "Tech B", Email: "b@test.example", Role: domain.RoleTechnician}, "Password123!")
	if err != nil {
		t.Fatal(err)
	}
	f.techB = service.Actor{UserID: tb.ID, Name: tb.Name, Role: tb.Role}

	cust, err := svc.Customers.Create(ctx, f.dispatcher, domain.Customer{Name: "Acme"})
	if err != nil {
		t.Fatal(err)
	}
	f.customerID = cust.ID
	loc, err := svc.Customers.CreateLocation(ctx, f.dispatcher, cust.ID, domain.Location{Name: "HQ", Address: "1 Main St", City: "Leeds"})
	if err != nil {
		t.Fatal(err)
	}
	f.locationID = loc.ID
	eq, err := svc.Equipment.Create(ctx, f.dispatcher, domain.Equipment{LocationID: loc.ID, Name: "Chiller", EquipmentType: "HVAC", SerialNumber: "CH-1"})
	if err != nil {
		t.Fatal(err)
	}
	f.equipID = eq.ID
	part, err := svc.Parts.Create(ctx, f.dispatcher, domain.Part{SKU: "flt-1", Name: "Filter", Unit: "each", StockQty: 5, ReorderLevel: 1})
	if err != nil {
		t.Fatal(err)
	}
	f.partID = part.ID
	return f
}

func (f *fixture) newJob(t *testing.T, tech *int64, scheduled bool) domain.WorkOrder {
	t.Helper()
	in := domain.WorkOrderInput{
		Title: "Service call", CustomerID: f.customerID, LocationID: f.locationID, EquipmentID: &f.equipID,
		Type: domain.TypeRepair, Priority: domain.PriorityHigh,
	}
	if tech != nil {
		in.TechnicianID = tech
	}
	if scheduled {
		at := fixedNow.Add(time.Hour)
		in.ScheduledAt = &at
	}
	wo, err := f.svc.WorkOrders.Create(f.ctx, f.dispatcher, in)
	if err != nil {
		t.Fatalf("create work order: %v", err)
	}
	return wo
}

func expectErr(t *testing.T, err, target error) {
	t.Helper()
	if !errors.Is(err, target) {
		t.Fatalf("error = %v, want %v", err, target)
	}
}

func TestTechnicianCannotCreateWorkOrders(t *testing.T) {
	f := newFixture(t)
	_, err := f.svc.WorkOrders.Create(f.ctx, f.techA, domain.WorkOrderInput{
		Title: "Nope", CustomerID: f.customerID, LocationID: f.locationID, Type: domain.TypeRepair, Priority: domain.PriorityLow,
	})
	expectErr(t, err, domain.ErrForbidden)
}

func TestWorkOrderLifecycleAndReport(t *testing.T) {
	f := newFixture(t)
	id := f.techA.UserID
	wo := f.newJob(t, &id, true)
	if wo.Status != domain.StatusScheduled || wo.Number == "" {
		t.Fatalf("new scheduled job: status=%s number=%q", wo.Status, wo.Number)
	}

	if _, err := f.svc.WorkOrders.Transition(f.ctx, f.techA, wo.ID, domain.StatusInProgress, "arrived"); err != nil {
		t.Fatalf("start job: %v", err)
	}
	_, err := f.svc.WorkOrders.Complete(f.ctx, f.techA, wo.ID, domain.ReportInput{Summary: "  "})
	var ve *domain.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("empty summary should fail validation, got %v", err)
	}

	done, err := f.svc.WorkOrders.Complete(f.ctx, f.techA, wo.ID, domain.ReportInput{Summary: "Replaced filter", LaborMinutes: 45})
	if err != nil {
		t.Fatalf("complete: %v", err)
	}
	if done.Status != domain.StatusCompleted || done.CompletedAt == nil {
		t.Fatalf("completed job: %+v", done)
	}
	rep, err := f.svc.WorkOrders.Report(f.ctx, f.dispatcher, wo.ID)
	if err != nil || rep.Summary != "Replaced filter" || rep.TechnicianID != f.techA.UserID {
		t.Fatalf("report = %+v, err = %v", rep, err)
	}
	_, err = f.svc.WorkOrders.Transition(f.ctx, f.dispatcher, wo.ID, domain.StatusOnHold, "")
	expectErr(t, err, domain.ErrConflict)

	events, err := f.svc.WorkOrders.Events(f.ctx, f.dispatcher, wo.ID)
	if err != nil || len(events) != 3 {
		t.Fatalf("expected 3 history events (created, started, completed), got %d (err %v)", len(events), err)
	}
}

func TestStatusRulesAndRoleLimits(t *testing.T) {
	f := newFixture(t)
	wo := f.newJob(t, nil, false)

	_, err := f.svc.WorkOrders.Transition(f.ctx, f.dispatcher, wo.ID, domain.StatusInProgress, "")
	expectErr(t, err, domain.ErrConflict)

	_, err = f.svc.WorkOrders.Transition(f.ctx, f.dispatcher, wo.ID, domain.StatusScheduled, "")
	expectErr(t, err, domain.ErrConflict)

	_, err = f.svc.WorkOrders.Transition(f.ctx, f.dispatcher, wo.ID, domain.Status("bogus"), "")
	var ve *domain.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("invalid status should be a validation error, got %v", err)
	}

	id := f.techA.UserID
	if _, err := f.svc.WorkOrders.Assign(f.ctx, f.dispatcher, wo.ID, &id); err != nil {
		t.Fatalf("assign: %v", err)
	}
	_, err = f.svc.WorkOrders.Transition(f.ctx, f.techA, wo.ID, domain.StatusCancelled, "")
	expectErr(t, err, domain.ErrForbidden)
}

func TestTechniciansOnlySeeTheirOwnJobs(t *testing.T) {
	f := newFixture(t)
	idA := f.techA.UserID
	wo := f.newJob(t, &idA, true)

	_, err := f.svc.WorkOrders.Get(f.ctx, f.techB, wo.ID)
	expectErr(t, err, domain.ErrNotFound)

	list, err := f.svc.WorkOrders.List(f.ctx, f.techB, domain.WorkOrderFilter{Page: domain.Page{Number: 1, Size: 10}})
	if err != nil || list.Total != 0 {
		t.Fatalf("tech B should see no jobs, got total=%d err=%v", list.Total, err)
	}
	list, err = f.svc.WorkOrders.List(f.ctx, f.techA, domain.WorkOrderFilter{Page: domain.Page{Number: 1, Size: 10}})
	if err != nil || list.Total != 1 {
		t.Fatalf("tech A should see one job, got total=%d err=%v", list.Total, err)
	}
}

func TestAssignRejectsNonTechnicianAndClosedJobs(t *testing.T) {
	f := newFixture(t)
	wo := f.newJob(t, nil, false)
	dispID := f.dispatcher.UserID
	_, err := f.svc.WorkOrders.Assign(f.ctx, f.dispatcher, wo.ID, &dispID)
	var ve *domain.ValidationError
	if !errors.As(err, &ve) || ve.Fields["technician_id"] == "" {
		t.Fatalf("assigning a dispatcher should fail, got %v", err)
	}

	if _, err := f.svc.WorkOrders.Transition(f.ctx, f.dispatcher, wo.ID, domain.StatusCancelled, "no longer needed"); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	idA := f.techA.UserID
	_, err = f.svc.WorkOrders.Assign(f.ctx, f.dispatcher, wo.ID, &idA)
	expectErr(t, err, domain.ErrConflict)
}

func TestPartUsageIsAtomicAndRecordsHistory(t *testing.T) {
	f := newFixture(t)
	id := f.techA.UserID
	wo := f.newJob(t, &id, true)
	if _, err := f.svc.WorkOrders.Transition(f.ctx, f.techA, wo.ID, domain.StatusInProgress, ""); err != nil {
		t.Fatal(err)
	}

	part, err := f.svc.WorkOrders.RecordPartUsage(f.ctx, f.techA, wo.ID, f.partID, 3)
	if err != nil || part.StockQty != 2 {
		t.Fatalf("usage of 3: stock=%d err=%v, want 2", part.StockQty, err)
	}
	_, err = f.svc.WorkOrders.RecordPartUsage(f.ctx, f.techA, wo.ID, f.partID, 3)
	expectErr(t, err, domain.ErrConflict)

	after, _ := f.svc.Parts.Get(f.ctx, f.partID)
	if after.StockQty != 2 {
		t.Errorf("failed usage must not change stock, got %d", after.StockQty)
	}
	moves, _ := f.svc.Parts.Movements(f.ctx, f.partID)
	if len(moves) != 1 || moves[0].Delta != -3 || moves[0].Kind != "usage" {
		t.Errorf("movements = %+v", moves)
	}
}

func TestPartUsageNeedsInProgressJob(t *testing.T) {
	f := newFixture(t)
	wo := f.newJob(t, nil, false)
	_, err := f.svc.WorkOrders.RecordPartUsage(f.ctx, f.dispatcher, wo.ID, f.partID, 1)
	expectErr(t, err, domain.ErrConflict)
}

func TestStockAdjustmentRules(t *testing.T) {
	f := newFixture(t)
	if _, err := f.svc.Parts.Adjust(f.ctx, f.dispatcher, f.partID, 0, "noop"); err == nil {
		t.Error("zero delta should be rejected")
	}
	if _, err := f.svc.Parts.Adjust(f.ctx, f.techA, f.partID, 4, "restock"); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("technician adjusting stock: err = %v, want forbidden", err)
	}
	p, err := f.svc.Parts.Adjust(f.ctx, f.dispatcher, f.partID, 10, "Supplier delivery")
	if err != nil || p.StockQty != 15 {
		t.Fatalf("restock: stock=%d err=%v", p.StockQty, err)
	}
}

func TestUserManagementRules(t *testing.T) {
	f := newFixture(t)
	_, err := f.svc.Users.Create(f.ctx, f.dispatcher, domain.User{Name: "X", Email: "x@test.example", Role: domain.RoleTechnician}, "Password123!")
	expectErr(t, err, domain.ErrForbidden)

	_, err = f.svc.Users.Create(f.ctx, f.admin, domain.User{Name: "Dup", Email: "A@test.example", Role: domain.RoleTechnician}, "Password123!")
	expectErr(t, err, domain.ErrConflict)

	_, err = f.svc.Users.Update(f.ctx, f.admin, f.admin.UserID, domain.User{Name: "Root", Email: "root@test.example", Role: domain.RoleAdmin, Active: false}, "")
	expectErr(t, err, domain.ErrConflict)

	list, err := f.svc.Users.List(f.ctx, f.dispatcher, domain.UserFilter{Page: domain.Page{Number: 1, Size: 10}})
	if err != nil || list.Total != 2 {
		t.Errorf("dispatcher should see the two technicians, got total=%d err=%v", list.Total, err)
	}
}

func TestLoginAndAuthentication(t *testing.T) {
	f := newFixture(t)
	hasher := auth.NewHasher(1000)
	signer, _ := auth.NewSigner("test-signing-secret-0123456789", time.Hour)
	authSvc := service.NewServices(f.repos, hasher, signer, func() time.Time { return fixedNow }).Auth

	_, _, err := authSvc.Login(f.ctx, "root@test.example", "nope")
	expectErr(t, err, domain.ErrUnauthorized)

	token, user, err := authSvc.Login(f.ctx, " ROOT@test.example ", "Password123!")
	if err != nil || user.Role != domain.RoleAdmin || token == "" {
		t.Fatalf("login: err=%v user=%+v", err, user)
	}
	actor, err := authSvc.Authenticate(f.ctx, token)
	if err != nil || actor.UserID != f.admin.UserID {
		t.Fatalf("authenticate: actor=%+v err=%v", actor, err)
	}

	if _, err := f.svc.Users.Update(f.ctx, f.admin, f.techB.UserID, domain.User{Name: "Tech B", Email: "b@test.example", Role: domain.RoleTechnician, Active: false}, ""); err != nil {
		t.Fatal(err)
	}
	_, _, err = authSvc.Login(f.ctx, "b@test.example", "Password123!")
	expectErr(t, err, domain.ErrUnauthorized)
}

func TestDashboardStatsRespectScope(t *testing.T) {
	f := newFixture(t)
	idA, idB := f.techA.UserID, f.techB.UserID
	f.newJob(t, &idA, true)
	f.newJob(t, &idA, false)
	f.newJob(t, &idB, true)
	f.newJob(t, nil, false)

	all, err := f.svc.Dashboard.Stats(f.ctx, f.admin)
	if err != nil || all.Total != 4 || all.Unassigned != 1 || all.Open != 4 {
		t.Fatalf("admin stats = %+v err=%v", all, err)
	}
	mine, err := f.svc.Dashboard.Stats(f.ctx, f.techA)
	if err != nil || mine.Total != 2 {
		t.Fatalf("technician stats = %+v err=%v", mine, err)
	}
}

func TestLowStockFilter(t *testing.T) {
	f := newFixture(t)
	if _, err := f.svc.Parts.Create(f.ctx, f.dispatcher, domain.Part{SKU: "gsk-2", Name: "Gasket", Unit: "each", StockQty: 1, ReorderLevel: 1}); err != nil {
		t.Fatal(err)
	}
	res, err := f.svc.Parts.List(f.ctx, domain.PartFilter{LowStockOnly: true, Page: domain.Page{Number: 1, Size: 10}})
	if err != nil || res.Total != 1 {
		t.Fatalf("low stock: total=%d err=%v, want 1 (only the gasket is at its reorder level)", res.Total, err)
	}
}
