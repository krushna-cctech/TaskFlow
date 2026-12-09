package model

import "time"

// Task statuses: how far the work is.
const (
	StatusTodo       = "todo"
	StatusInProgress = "in_progress"
	StatusDone       = "done"
)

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
	Title       string
	Description *string
	DueDate     *time.Time // date only, stored as midnight UTC
	Priority    *string
	Status      string // todo, in_progress or done
	State       string // active, archived or trashed
	Version     int    // goes up on every change, used to catch conflicting edits

	ArchivedAt *time.Time
	TrashedAt  *time.Time
	// StateBeforeTrash remembers where a restored task goes back to:
	// the board (active) or the archive (archived).
	StateBeforeTrash string

	CreatedAt time.Time
	UpdatedAt time.Time
}

// TaskFilter holds the query parameters of GET /boards/{id}/tasks.
// Zero values mean "don't filter on this".
type TaskFilter struct {
	State      string
	Status     string
	Query      string
	Priorities []string
	DueFrom    *time.Time
	DueTo      *time.Time
	Limit      int
	Cursor     string
}

// TaskPage is one page of the task list. NextCursor is nil on the last page.
type TaskPage struct {
	Items      []Task
	NextCursor *string
}

// TaskUpdate is a PATCH request. A nil Title or Status means "keep it". For
// the fields that can be cleared, the *Set flag tells "sent as null" (clear
// it) apart from "not sent" (keep it).
type TaskUpdate struct {
	Version int

	Title  *string
	Status *string

	DescriptionSet bool
	Description    *string

	DueDateSet bool
	DueDate    *time.Time

	PrioritySet bool
	Priority    *string
}
