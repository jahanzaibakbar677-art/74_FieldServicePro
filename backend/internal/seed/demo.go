// Package seed loads a small, realistic demo data set through the service layer.
// It runs only when the user table is empty, so restarts are harmless.
package seed

import (
	"context"
	"fmt"
	"time"

	"github.com/fieldservicepro/backend/internal/auth"
	"github.com/fieldservicepro/backend/internal/domain"
	"github.com/fieldservicepro/backend/internal/service"
)

// DemoPassword is the password of every demo account. Change it before any real use.
const DemoPassword = "Demo12345!"

type siteSpec struct {
	name, address, city, postal string
}

type customerSpec struct {
	name, email, phone string
	sites              []siteSpec
}

type equipmentSpec struct {
	customer, site                       int // indexes into customers and that customer's sites
	name, kind, maker, model, serial, on string
}

// Run creates demo users, customers, equipment, parts and work orders in various states.
func Run(ctx context.Context, repos service.Repositories, svc *service.Services, hasher auth.Hasher) error {
	existing, err := repos.Users.List(ctx, domain.UserFilter{Page: domain.Page{Number: 1, Size: 1}})
	if err != nil {
		return err
	}
	if existing.Total > 0 {
		return nil
	}

	hash, err := hasher.Hash(DemoPassword)
	if err != nil {
		return err
	}
	admin, err := repos.Users.Create(ctx, domain.User{
		Name: "Alex Morgan", Email: "admin@fieldservicepro.local", Phone: "+1 555 0100",
		Role: domain.RoleAdmin, Active: true, PasswordHash: hash,
	})
	if err != nil {
		return fmt.Errorf("create admin: %w", err)
	}
	adm := service.Actor{UserID: admin.ID, Name: admin.Name, Role: admin.Role}

	dispatcher, err := svc.Users.Create(ctx, adm, domain.User{
		Name: "Dana Ruiz", Email: "dispatcher@fieldservicepro.local", Phone: "+1 555 0110", Role: domain.RoleDispatcher,
	}, DemoPassword)
	if err != nil {
		return err
	}
	disp := service.Actor{UserID: dispatcher.ID, Name: dispatcher.Name, Role: dispatcher.Role}

	techSpecs := []struct{ name, email string }{
		{"Sam Okafor", "sam@fieldservicepro.local"},
		{"Priya Nair", "priya@fieldservicepro.local"},
		{"Leo Brandt", "leo@fieldservicepro.local"},
	}
	var techs []service.Actor
	for _, t := range techSpecs {
		u, err := svc.Users.Create(ctx, adm, domain.User{Name: t.name, Email: t.email, Role: domain.RoleTechnician}, DemoPassword)
		if err != nil {
			return err
		}
		techs = append(techs, service.Actor{UserID: u.ID, Name: u.Name, Role: u.Role})
	}
	sam, priya, leo := techs[0], techs[1], techs[2]

	customers := []customerSpec{
		{"Northwind Hospitality", "ops@northwind.example", "+1 555 0200", []siteSpec{
			{"Harbor Hotel", "12 Quay Street", "Portsmouth", "PO1 3AB"},
			{"Central Kitchen", "4 Market Lane", "Portsmouth", "PO1 2CD"},
		}},
		{"Riverside Manufacturing", "facilities@riverside.example", "+1 555 0300", []siteSpec{
			{"Plant 2", "88 Mill Road", "Reading", "RG1 4EF"},
		}},
		{"Bluebird Clinics", "estates@bluebird.example", "+1 555 0400", []siteSpec{
			{"Eastgate Clinic", "7 Park Avenue", "Bristol", "BS2 1GH"},
			{"Westend Clinic", "22 High Street", "Bristol", "BS8 2JK"},
		}},
	}
	customerIDs := make([]int64, 0, len(customers))
	siteIDs := make([][]int64, 0, len(customers))
	for _, cs := range customers {
		c, err := svc.Customers.Create(ctx, disp, domain.Customer{Name: cs.name, Email: cs.email, Phone: cs.phone})
		if err != nil {
			return err
		}
		var locs []int64
		for _, ss := range cs.sites {
			loc, err := svc.Customers.CreateLocation(ctx, disp, c.ID, domain.Location{
				Name: ss.name, Address: ss.address, City: ss.city, PostalCode: ss.postal,
			})
			if err != nil {
				return err
			}
			locs = append(locs, loc.ID)
		}
		customerIDs = append(customerIDs, c.ID)
		siteIDs = append(siteIDs, locs)
	}

	equipment := []equipmentSpec{
		{0, 0, "Walk-in Cooler", "Refrigeration", "Carrier", "WIC-400", "HTL-RF-1001", "2021-03-15"},
		{0, 0, "Dishwasher", "Commercial Kitchen", "Hobart", "AM15", "HTL-DW-2044", "2020-06-01"},
		{0, 1, "Combi Oven", "Commercial Kitchen", "Rational", "iCombi Pro", "CK-OV-0077", "2022-09-20"},
		{1, 0, "Hydraulic Press", "Industrial", "Schuler", "HP-220", "RIV-HP-9001", "2018-01-10"},
		{1, 0, "Conveyor Line 3", "Industrial", "Dorner", "3200", "RIV-CV-3003", "2019-11-05"},
		{2, 0, "Autoclave", "Sterilisation", "Tuttnauer", "3870EA", "BBC-AC-5010", "2023-02-14"},
		{2, 1, "Backup Generator", "Power", "Generac", "G22", "BBC-GN-6020", "2017-07-30"},
	}
	equipIDs := make([]int64, 0, len(equipment))
	for _, eq := range equipment {
		e, err := svc.Equipment.Create(ctx, disp, domain.Equipment{
			LocationID: siteIDs[eq.customer][eq.site], Name: eq.name, EquipmentType: eq.kind,
			Manufacturer: eq.maker, Model: eq.model, SerialNumber: eq.serial, InstalledOn: eq.on,
		})
		if err != nil {
			return err
		}
		equipIDs = append(equipIDs, e.ID)
	}

	parts := []domain.Part{
		{SKU: "FLT-100", Name: "Compressor air filter", Unit: "each", StockQty: 12, ReorderLevel: 4, UnitCostCents: 2450},
		{SKU: "GSK-220", Name: "Door gasket (cooler)", Unit: "each", StockQty: 6, ReorderLevel: 2, UnitCostCents: 3975},
		{SKU: "BLT-M8", Name: "M8 stainless bolt pack", Unit: "pack", StockQty: 40, ReorderLevel: 10, UnitCostCents: 899},
		{SKU: "OIL-HYD", Name: "Hydraulic oil 20L", Unit: "drum", StockQty: 3, ReorderLevel: 3, UnitCostCents: 8400},
		{SKU: "BRG-6205", Name: "Deep groove bearing 6205", Unit: "each", StockQty: 8, ReorderLevel: 4, UnitCostCents: 1250},
		{SKU: "HTR-3KW", Name: "Heating element 3kW", Unit: "each", StockQty: 2, ReorderLevel: 2, UnitCostCents: 6150},
	}
	partIDs := make([]int64, 0, len(parts))
	for _, p := range parts {
		created, err := svc.Parts.Create(ctx, disp, p)
		if err != nil {
			return err
		}
		partIDs = append(partIDs, created.ID)
	}

	return seedWorkOrders(ctx, svc, disp, workOrderContext{
		customers: customerIDs,
		sites:     siteIDs,
		equipment: equipIDs,
		parts:     partIDs,
		sam:       sam, priya: priya, leo: leo,
	})
}

type workOrderContext struct {
	customers []int64
	sites     [][]int64
	equipment []int64
	parts     []int64
	sam       service.Actor
	priya     service.Actor
	leo       service.Actor
}

// seedWorkOrders creates jobs in different states and drives some of them through the workflow.
// Indexes refer to the slices in workOrderContext, in the order they were created above.
func seedWorkOrders(ctx context.Context, svc *service.Services, disp service.Actor, c workOrderContext) error {
	now := time.Now().UTC()
	ago := func(d time.Duration) *time.Time { t := now.Add(-d); return &t }
	ahead := func(d time.Duration) *time.Time { t := now.Add(d); return &t }
	day := 24 * time.Hour
	id := func(v int64) *int64 { return &v }

	// Site helpers: site 0 is Harbor Hotel (customer 0), 2 is Plant 2, 3 is Eastgate, 4 is Westend.
	harborCust, harborLoc := c.customers[0], c.sites[0][0]
	plantCust, plantLoc := c.customers[1], c.sites[1][0]
	eastCust, eastLoc := c.customers[2], c.sites[2][0]
	westCust, westLoc := c.customers[2], c.sites[2][1]
	kitchenLoc := c.sites[0][1]

	// 1. Unassigned urgent repair, overdue by a day.
	if _, err := svc.WorkOrders.Create(ctx, disp, domain.WorkOrderInput{
		Title: "Walk-in cooler not holding temperature", Description: "Kitchen reports 9C at the cooler door.",
		CustomerID: harborCust, LocationID: harborLoc, EquipmentID: id(c.equipment[0]),
		Type: domain.TypeRepair, Priority: domain.PriorityUrgent, DeadlineAt: ago(day),
	}); err != nil {
		return err
	}

	// 2. Scheduled maintenance for Sam.
	if _, err := svc.WorkOrders.Create(ctx, disp, domain.WorkOrderInput{
		Title: "Dishwasher descaling and spray arm check", Description: "Quarterly preventive maintenance.",
		CustomerID: harborCust, LocationID: harborLoc, EquipmentID: id(c.equipment[1]),
		Type: domain.TypeMaintenance, Priority: domain.PriorityMedium, DeadlineAt: ahead(7 * day),
		TechnicianID: id(c.sam.UserID), ScheduledAt: ahead(day),
	}); err != nil {
		return err
	}

	// 3. Hydraulic press leak: Priya starts the job and records a part.
	press, err := svc.WorkOrders.Create(ctx, disp, domain.WorkOrderInput{
		Title: "Hydraulic press seal leak", Description: "Oil seeping from the ram seal under load.",
		CustomerID: plantCust, LocationID: plantLoc, EquipmentID: id(c.equipment[3]),
		Type: domain.TypeRepair, Priority: domain.PriorityHigh, DeadlineAt: ahead(2 * day),
		TechnicianID: id(c.priya.UserID), ScheduledAt: ago(time.Hour),
	})
	if err != nil {
		return err
	}
	if _, err := svc.WorkOrders.Transition(ctx, c.priya, press.ID, domain.StatusInProgress, "On site"); err != nil {
		return err
	}
	if _, err := svc.WorkOrders.RecordPartUsage(ctx, c.priya, press.ID, c.parts[3], 1); err != nil {
		return err
	}

	// 4. Conveyor inspection completed by Leo with a service report.
	conveyor, err := svc.WorkOrders.Create(ctx, disp, domain.WorkOrderInput{
		Title: "Conveyor belt alignment inspection", Description: "Belt drifting to the left on Line 3.",
		CustomerID: plantCust, LocationID: plantLoc, EquipmentID: id(c.equipment[4]),
		Type: domain.TypeInspection, Priority: domain.PriorityLow, DeadlineAt: ago(3 * day),
		TechnicianID: id(c.leo.UserID), ScheduledAt: ago(3 * day),
	})
	if err != nil {
		return err
	}
	if _, err := svc.WorkOrders.Transition(ctx, c.leo, conveyor.ID, domain.StatusInProgress, ""); err != nil {
		return err
	}
	if _, err := svc.WorkOrders.Complete(ctx, c.leo, conveyor.ID, domain.ReportInput{
		Summary:      "Belt tracking adjusted and idler roller squared.",
		Findings:     "Idler roller 2 was out of square by about 3mm.",
		Resolution:   "Re-squared the roller and re-tensioned the belt; ran 30 minutes under load.",
		LaborMinutes: 95,
	}); err != nil {
		return err
	}

	// 5. Autoclave service put on hold, waiting for a gasket.
	autoclave, err := svc.WorkOrders.Create(ctx, disp, domain.WorkOrderInput{
		Title: "Autoclave annual service", Description: "Annual validation and door gasket replacement.",
		CustomerID: eastCust, LocationID: eastLoc, EquipmentID: id(c.equipment[5]),
		Type: domain.TypeMaintenance, Priority: domain.PriorityHigh, DeadlineAt: ahead(5 * day),
		TechnicianID: id(c.sam.UserID), ScheduledAt: ahead(5 * day),
	})
	if err != nil {
		return err
	}
	if _, err := svc.WorkOrders.Transition(ctx, disp, autoclave.ID, domain.StatusOnHold, "Gasket on backorder"); err != nil {
		return err
	}

	// 6. Generator load test failed; not yet assigned and past its deadline.
	if _, err := svc.WorkOrders.Create(ctx, disp, domain.WorkOrderInput{
		Title: "Backup generator failed load test", Description: "Tripped on the 50% load step.",
		CustomerID: westCust, LocationID: westLoc, EquipmentID: id(c.equipment[6]),
		Type: domain.TypeRepair, Priority: domain.PriorityUrgent, DeadlineAt: ago(day),
	}); err != nil {
		return err
	}

	// 7. Cancelled installation request.
	cancelled, err := svc.WorkOrders.Create(ctx, disp, domain.WorkOrderInput{
		Title: "Install extraction hood over combi oven", Description: "Customer postponed the refit.",
		CustomerID: harborCust, LocationID: kitchenLoc, EquipmentID: id(c.equipment[2]),
		Type: domain.TypeInstallation, Priority: domain.PriorityMedium,
	})
	if err != nil {
		return err
	}
	if _, err := svc.WorkOrders.Transition(ctx, disp, cancelled.ID, domain.StatusCancelled, "Postponed by customer"); err != nil {
		return err
	}

	// 8. Quarterly walk-through scheduled for next week.
	if _, err := svc.WorkOrders.Create(ctx, disp, domain.WorkOrderInput{
		Title: "Quarterly site walk-through", Description: "General condition check across the hotel kitchen.",
		CustomerID: harborCust, LocationID: kitchenLoc,
		Type: domain.TypeInspection, Priority: domain.PriorityLow, DeadlineAt: ahead(14 * day),
		TechnicianID: id(c.leo.UserID), ScheduledAt: ahead(7 * day),
	}); err != nil {
		return err
	}

	// Silence unused-variable warnings for IDs kept for readability above.
	_ = eastCust
	return nil
}
