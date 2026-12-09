package model

import "time"

// The three fixed columns every board gets (US-01).
const (
	ColumnTodo       = "todo"
	ColumnInProgress = "in_progress"
	ColumnDone       = "done"
)

type Board struct {
	ID        int64
	Name      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Column is one of a board's three columns. Position is the left-to-right
// order on the board (0, 1, 2), not the order of tasks.
type Column struct {
	ID       int64
	BoardID  int64
	Kind     string
	Name     string
	Position int
}

// TaskCounts is how many tasks a board has in each state.
type TaskCounts struct {
	Active   int
	Archived int
	Trashed  int
}

// BoardDetails is what GET /boards/{id} returns: the board, its columns and
// its task counts.
type BoardDetails struct {
	Board
	Columns []Column
	Counts  TaskCounts
}
