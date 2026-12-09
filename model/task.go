package model

import "time"

// Task states. A task is on the board (active), put away (archived) or in
// the trash (trashed).
const (
	StateActive   = "active"
	StateArchived = "archived"
	StateTrashed  = "trashed"
)

// Task priorities.
const (
	PriorityLow    = "low"
	PriorityMedium = "medium"
	PriorityHigh   = "high"
)

type Task struct {
	ID          int64
	BoardID     int64
	ColumnID    int64 // kept while archived or trashed, so the task can go back
	Title       string
	Description *string
	DueDate     *time.Time // date only, stored as midnight UTC
	Priority    *string
	State       string
	Position    int64 // top-to-bottom order inside the column
	Version     int   // goes up on every edit, used to catch conflicting edits

	ArchivedAt *time.Time
	TrashedAt  *time.Time
	// StateBeforeTrash remembers where a restored task goes back to:
	// the board (active) or the archive (archived).
	StateBeforeTrash string

	CreatedAt time.Time
	UpdatedAt time.Time

	// IsOverdue is not stored, the service works it out on every read.
	IsOverdue bool
}

// TaskFilter holds the query parameters of GET /boards/{id}/tasks.
// Zero values mean "don't filter on this".
type TaskFilter struct {
	State      string
	Query      string
	ColumnID   int64
	Priorities []string
	DueFrom    *time.Time
	DueTo      *time.Time
	Overdue    bool
	Limit      int
	Cursor     string
}

// TaskPage is one page of the task list. NextCursor is nil on the last page.
type TaskPage struct {
	Items      []Task
	NextCursor *string
}

// TaskUpdate is a PATCH request. For the fields that can be cleared, the
// *Set flag tells "sent as null" (clear it) apart from "not sent" (keep it).
type TaskUpdate struct {
	Version int

	Title *string

	DescriptionSet bool
	Description    *string

	DueDateSet bool
	DueDate    *time.Time

	PrioritySet bool
	Priority    *string
}
