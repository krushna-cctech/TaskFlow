package model

import "time"

// Task states. Only active tasks exist for now; archive and trash come later.
const StateActive = "active"

// Task priorities.
const (
	PriorityLow    = "low"
	PriorityMedium = "medium"
	PriorityHigh   = "high"
)

// Column kinds.
const (
	ColumnTodo       = "todo"
	ColumnInProgress = "in_progress"
	ColumnDone       = "done"
)

// Column is one of the three fixed columns of a board.
type Column struct {
	ID   int64
	Kind string
	Name string
}

type Task struct {
	ID          int64
	BoardID     int64
	ColumnID    int64
	Title       string
	Description *string
	DueDate     *time.Time // date only, stored as midnight UTC
	Priority    *string
	State       string
	Position    int64
	Version     int
	CreatedAt   time.Time
	UpdatedAt   time.Time

	// IsOverdue is not stored, the service fills it in.
	IsOverdue bool
}

// TaskUpdate holds the fields of a PATCH request. A nil field is left as it is.
type TaskUpdate struct {
	Version     int
	Title       *string
	Description *string
	DueDate     *time.Time
	Priority    *string
}
