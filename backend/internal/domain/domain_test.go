package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/fieldservicepro/backend/internal/domain"
)

func TestCanTransition(t *testing.T) {
	cases := []struct {
		from, to domain.Status
		want     bool
	}{
		{domain.StatusNew, domain.StatusScheduled, true},
		{domain.StatusNew, domain.StatusInProgress, false},
		{domain.StatusScheduled, domain.StatusInProgress, true},
		{domain.StatusScheduled, domain.StatusOnHold, true},
		{domain.StatusInProgress, domain.StatusCompleted, true},
		{domain.StatusInProgress, domain.StatusCancelled, false},
		{domain.StatusOnHold, domain.StatusInProgress, true},
		{domain.StatusOnHold, domain.StatusCompleted, false},
		{domain.StatusCompleted, domain.StatusInProgress, false},
		{domain.StatusCancelled, domain.StatusNew, false},
	}
	for _, c := range cases {
		if got := domain.CanTransition(c.from, c.to); got != c.want {
			t.Errorf("CanTransition(%s, %s) = %v, want %v", c.from, c.to, got, c.want)
		}
	}
}

func TestStatusValidity(t *testing.T) {
	if !domain.StatusOnHold.Valid() {
		t.Error("on_hold should be valid")
	}
	if domain.Status("archived").Valid() {
		t.Error("archived should be invalid")
	}
}

func TestValidateCustomer(t *testing.T) {
	err := domain.ValidateCustomer(domain.Customer{Name: "   ", Email: "not-an-email"})
	var ve *domain.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("expected a validation error, got %v", err)
	}
	if ve.Fields["name"] == "" || ve.Fields["email"] == "" {
		t.Errorf("expected name and email errors, got %v", ve.Fields)
	}
	if err := domain.ValidateCustomer(domain.Customer{Name: "Acme Ltd", Email: "ops@acme.example"}); err != nil {
		t.Errorf("valid customer rejected: %v", err)
	}
}

func TestValidatePartRejectsNegativeStock(t *testing.T) {
	err := domain.ValidatePart(domain.Part{SKU: "X-1", Name: "Filter", Unit: "each", StockQty: -1})
	var ve *domain.ValidationError
	if !errors.As(err, &ve) || ve.Fields["stock_qty"] == "" {
		t.Fatalf("expected stock_qty error, got %v", err)
	}
}

func TestValidateWorkOrderInput(t *testing.T) {
	err := domain.ValidateWorkOrderInput(domain.WorkOrderInput{Title: "", Type: "bogus", Priority: domain.PriorityLow})
	var ve *domain.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("expected validation error, got %v", err)
	}
	for _, f := range []string{"title", "customer_id", "location_id", "type"} {
		if ve.Fields[f] == "" {
			t.Errorf("expected error for %s, got %v", f, ve.Fields)
		}
	}
}

func TestValidateReportRequiresSummary(t *testing.T) {
	if err := domain.ValidateReport(domain.ReportInput{LaborMinutes: 10}); err == nil {
		t.Error("expected summary to be required")
	}
	if err := domain.ValidateReport(domain.ReportInput{Summary: "Done", LaborMinutes: -5}); err == nil {
		t.Error("expected negative labour to be rejected")
	}
}

func TestPageNormalizedAndOffset(t *testing.T) {
	p := domain.Page{Number: 0, Size: 500}.Normalized()
	if p.Number != 1 || p.Size != domain.MaxPageSize {
		t.Errorf("normalized page = %+v", p)
	}
	if off := (domain.Page{Number: 3, Size: 10}).Offset(); off != 20 {
		t.Errorf("offset = %d, want 20", off)
	}
}

func TestIsOverdueAndLowStock(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)
	wo := domain.WorkOrder{Status: domain.StatusInProgress, DeadlineAt: &past}
	if !domain.IsOverdue(wo, now) {
		t.Error("open job past its deadline should be overdue")
	}
	wo.Status = domain.StatusCompleted
	if domain.IsOverdue(wo, now) {
		t.Error("completed job should not be overdue")
	}
	wo.Status, wo.DeadlineAt = domain.StatusInProgress, &future
	if domain.IsOverdue(wo, now) {
		t.Error("job before its deadline should not be overdue")
	}
	if !domain.LowStock(domain.Part{StockQty: 2, ReorderLevel: 2}) {
		t.Error("stock at reorder level should be low")
	}
	if domain.LowStock(domain.Part{StockQty: 3, ReorderLevel: 2}) {
		t.Error("stock above reorder level should not be low")
	}
}
