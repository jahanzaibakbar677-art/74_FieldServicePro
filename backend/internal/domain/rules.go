package domain

import "time"

// transitions lists the statuses each status may move to through the generic status action.
// Scheduling and completion have dedicated actions and are not expressed here as moves.
var transitions = map[Status][]Status{
	StatusNew:        {StatusScheduled, StatusCancelled},
	StatusScheduled:  {StatusInProgress, StatusOnHold, StatusCancelled},
	StatusInProgress: {StatusOnHold, StatusCompleted},
	StatusOnHold:     {StatusInProgress, StatusCancelled},
	StatusCompleted:  nil,
	StatusCancelled:  nil,
}

// CanTransition reports whether a work order may move from one status to another.
func CanTransition(from, to Status) bool {
	for _, next := range transitions[from] {
		if next == to {
			return true
		}
	}
	return false
}

// IsOpen reports whether a work order in status s still needs work.
func IsOpen(s Status) bool {
	return s != StatusCompleted && s != StatusCancelled
}

// IsOverdue reports whether an open work order has passed its deadline.
func IsOverdue(wo WorkOrder, now time.Time) bool {
	return wo.DeadlineAt != nil && IsOpen(wo.Status) && now.After(*wo.DeadlineAt)
}

// LowStock reports whether a part has reached its reorder level.
func LowStock(p Part) bool {
	return p.StockQty <= p.ReorderLevel
}
