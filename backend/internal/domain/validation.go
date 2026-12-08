package domain

import (
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"
)

// FieldErrors maps a field name to a human-readable problem.
type FieldErrors map[string]string

// ValidationError is returned when input fails validation.
type ValidationError struct {
	Fields FieldErrors
}

func (e *ValidationError) Error() string { return "validation failed" }

// FieldError builds a validation error for a single field.
func FieldError(field, message string) error {
	return &ValidationError{Fields: FieldErrors{field: message}}
}

func (fe FieldErrors) err() error {
	if len(fe) == 0 {
		return nil
	}
	return &ValidationError{Fields: fe}
}

func (fe FieldErrors) text(field, value string, max int, required bool) {
	v := strings.TrimSpace(value)
	if v == "" {
		if required {
			fe[field] = "is required"
		}
		return
	}
	if utf8.RuneCountInString(v) > max {
		fe[field] = fmt.Sprintf("must be at most %d characters", max)
	}
}

func (fe FieldErrors) email(field, value string) {
	if _, err := mail.ParseAddress(strings.TrimSpace(value)); err != nil {
		fe[field] = "must be a valid email address"
	}
}

func (fe FieldErrors) positive(field string, id int64) {
	if id <= 0 {
		fe[field] = "is required"
	}
}

func (fe FieldErrors) nonNegative(field string, v int64) {
	if v < 0 {
		fe[field] = "must not be negative"
	}
}

// ValidateCustomer checks customer fields.
func ValidateCustomer(c Customer) error {
	fe := FieldErrors{}
	fe.text("name", c.Name, 120, true)
	if strings.TrimSpace(c.Email) != "" {
		fe.email("email", c.Email)
	}
	fe.text("phone", c.Phone, 30, false)
	fe.text("notes", c.Notes, 2000, false)
	return fe.err()
}

// ValidateLocation checks location fields.
func ValidateLocation(l Location) error {
	fe := FieldErrors{}
	fe.text("name", l.Name, 120, true)
	fe.text("address", l.Address, 200, true)
	fe.text("city", l.City, 100, true)
	fe.text("postal_code", l.PostalCode, 20, false)
	fe.text("notes", l.Notes, 1000, false)
	return fe.err()
}

// ValidateEquipment checks equipment fields.
func ValidateEquipment(e Equipment) error {
	fe := FieldErrors{}
	fe.positive("location_id", e.LocationID)
	fe.text("name", e.Name, 120, true)
	fe.text("equipment_type", e.EquipmentType, 60, true)
	fe.text("manufacturer", e.Manufacturer, 80, false)
	fe.text("model", e.Model, 80, false)
	fe.text("serial_number", e.SerialNumber, 80, true)
	if e.InstalledOn != "" {
		if _, err := time.Parse("2006-01-02", e.InstalledOn); err != nil {
			fe["installed_on"] = "must be a date in YYYY-MM-DD format"
		}
	}
	fe.text("notes", e.Notes, 1000, false)
	return fe.err()
}

// ValidatePart checks inventory item fields. Stock levels must not be negative.
func ValidatePart(p Part) error {
	fe := FieldErrors{}
	fe.text("sku", p.SKU, 40, true)
	fe.text("name", p.Name, 120, true)
	fe.text("unit", p.Unit, 20, true)
	fe.text("description", p.Description, 1000, false)
	if p.StockQty < 0 {
		fe["stock_qty"] = "must not be negative"
	}
	if p.ReorderLevel < 0 {
		fe["reorder_level"] = "must not be negative"
	}
	fe.nonNegative("unit_cost_cents", p.UnitCostCents)
	return fe.err()
}

// ValidateUser checks account fields. A password is mandatory when passwordRequired is set;
// otherwise an empty password means "keep the current one".
func ValidateUser(u User, password string, passwordRequired bool) error {
	fe := FieldErrors{}
	fe.text("name", u.Name, 120, true)
	fe.email("email", u.Email)
	fe.text("phone", u.Phone, 30, false)
	if !u.Role.Valid() {
		fe["role"] = "is not a valid option"
	}
	if passwordRequired || password != "" {
		switch {
		case len(password) < 8:
			fe["password"] = "must be at least 8 characters"
		case len(password) > 128:
			fe["password"] = "must be at most 128 characters"
		}
	}
	return fe.err()
}

// ValidateWorkOrderInput checks the fields supplied when creating a work order.
func ValidateWorkOrderInput(in WorkOrderInput) error {
	fe := FieldErrors{}
	fe.text("title", in.Title, 150, true)
	fe.text("description", in.Description, 4000, false)
	fe.positive("customer_id", in.CustomerID)
	fe.positive("location_id", in.LocationID)
	if !in.Type.Valid() {
		fe["type"] = "is not a valid option"
	}
	if !in.Priority.Valid() {
		fe["priority"] = "is not a valid option"
	}
	return fe.err()
}

// ValidateReport checks a technician's completion report.
func ValidateReport(in ReportInput) error {
	fe := FieldErrors{}
	fe.text("summary", in.Summary, 2000, true)
	fe.text("findings", in.Findings, 4000, false)
	fe.text("resolution", in.Resolution, 4000, false)
	if in.LaborMinutes < 0 || in.LaborMinutes > 100000 {
		fe["labor_minutes"] = "must be between 0 and 100000"
	}
	return fe.err()
}
