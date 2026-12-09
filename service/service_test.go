package service

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/krushna-cctech/TaskFlow/model"
	"github.com/krushna-cctech/TaskFlow/repository"
)

var ctx = context.Background()

// newTestService returns a service with a fixed clock: 15 June 2026, 10:00 UTC.
func newTestService(t *testing.T) *service {
	t.Helper()
	s := NewService(repository.NewBoardRepository(), repository.NewTaskRepository()).(*service)
	s.now = func() time.Time { return time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC) }
	return s
}

// newBoard creates a board and returns it with its three columns.
func newBoard(t *testing.T, s *service) model.BoardDetails {
	t.Helper()
	board, err := s.CreateBoard(ctx, "Website")
	if err != nil {
		t.Fatal(err)
	}
	return board
}

func newTask(t *testing.T, s *service, board model.BoardDetails, column int, title string) model.Task {
	t.Helper()
	task, err := s.CreateTask(ctx, model.Task{BoardID: board.ID, ColumnID: board.Columns[column].ID, Title: title})
	if err != nil {
		t.Fatal(err)
	}
	return task
}

func ptr[T any](v T) *T { return &v }

func date(s string) *time.Time {
	d, _ := time.Parse("2006-01-02", s)
	return &d
}

func TestBoardRules(t *testing.T) {
	s := newTestService(t)

	// Name is trimmed and gets the three fixed columns.
	board, err := s.CreateBoard(ctx, "  Website  ")
	if err != nil || board.Name != "Website" || len(board.Columns) != 3 || board.Columns[2].Kind != model.ColumnDone {
		t.Fatalf("create: %+v %v", board, err)
	}

	// Blank and too long names are rejected.
	for _, name := range []string{"   ", string(make([]rune, 101))} {
		var v *ValidationError
		if _, err := s.CreateBoard(ctx, name); !errors.As(err, &v) {
			t.Fatalf("name %q: want validation error, got %v", name, err)
		}
	}

	// Delete needs the exact name and removes the tasks too.
	task := newTask(t, s, board, 0, "Task")
	if err := s.DeleteBoard(ctx, board.ID, "website"); !errors.Is(err, ErrConfirmNameMismatch) {
		t.Fatalf("wrong name: got %v", err)
	}
	if err := s.DeleteBoard(ctx, board.ID, "Website"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetTask(ctx, task.ID); !errors.Is(err, repository.ErrTaskNotFound) {
		t.Fatalf("task should be gone, got %v", err)
	}
}

func TestBoardListNewestFirst(t *testing.T) {
	s := newTestService(t)
	first := newBoard(t, s)
	second := newBoard(t, s)

	// Working on the first board makes it the most recent one.
	s.now = func() time.Time { return time.Date(2026, 6, 15, 11, 0, 0, 0, time.UTC) }
	newTask(t, s, first, 0, "Task")

	boards, _ := s.ListBoards(ctx)
	if boards[0].ID != first.ID || boards[1].ID != second.ID {
		t.Fatalf("wrong order: %+v", boards)
	}
}

func TestCreateTaskGoesToBottom(t *testing.T) {
	s := newTestService(t)
	board := newBoard(t, s)

	a := newTask(t, s, board, 0, "A")
	b := newTask(t, s, board, 0, "B")
	if a.Position != 1024 || b.Position != 2048 || a.Version != 1 || a.State != model.StateActive {
		t.Fatalf("got %+v and %+v", a, b)
	}

	// All invalid fields are reported together.
	_, err := s.CreateTask(ctx, model.Task{BoardID: board.ID, ColumnID: 999, Title: " ", Priority: ptr("urgent")})
	var v *ValidationError
	if !errors.As(err, &v) || len(v.Fields) != 3 {
		t.Fatalf("want 3 field errors, got %v", err)
	}
}

func TestOverdue(t *testing.T) {
	s := newTestService(t)
	board := newBoard(t, s)

	late, _ := s.CreateTask(ctx, model.Task{BoardID: board.ID, ColumnID: board.Columns[0].ID, Title: "Late", DueDate: date("2026-06-14")})
	today, _ := s.CreateTask(ctx, model.Task{BoardID: board.ID, ColumnID: board.Columns[0].ID, Title: "Today", DueDate: date("2026-06-15")})
	done, _ := s.CreateTask(ctx, model.Task{BoardID: board.ID, ColumnID: board.Columns[2].ID, Title: "Done", DueDate: date("2026-06-01")})

	if !late.IsOverdue || today.IsOverdue || done.IsOverdue {
		t.Fatalf("overdue: late=%v today=%v done=%v", late.IsOverdue, today.IsOverdue, done.IsOverdue)
	}
}

func TestUpdateTask(t *testing.T) {
	s := newTestService(t)
	board := newBoard(t, s)
	task, _ := s.CreateTask(ctx, model.Task{BoardID: board.ID, ColumnID: board.Columns[0].ID, Title: "Old", Priority: ptr("high")})

	// Change the title and clear the priority.
	updated, err := s.UpdateTask(ctx, task.ID, model.TaskUpdate{Version: 1, Title: ptr("New"), PrioritySet: true})
	if err != nil || updated.Title != "New" || updated.Priority != nil || updated.Version != 2 {
		t.Fatalf("update: %+v %v", updated, err)
	}

	// An edit based on version 1 now conflicts and returns the current task.
	_, err = s.UpdateTask(ctx, task.ID, model.TaskUpdate{Version: 1, Title: ptr("Stale")})
	var conflict *ConflictError
	if !errors.As(err, &conflict) || conflict.Current.Version != 2 || conflict.Current.Title != "New" {
		t.Fatalf("want conflict, got %v", err)
	}

	// Archived tasks are read-only.
	s.ArchiveTask(ctx, task.ID)
	if _, err := s.UpdateTask(ctx, task.ID, model.TaskUpdate{Version: 3, Title: ptr("x")}); !errors.Is(err, ErrTaskNotActive) {
		t.Fatalf("archived edit: got %v", err)
	}
}

func TestMoveTask(t *testing.T) {
	s := newTestService(t)
	board := newBoard(t, s)
	todo, doing := board.Columns[0].ID, board.Columns[1].ID
	a := newTask(t, s, board, 0, "A")
	b := newTask(t, s, board, 0, "B")
	c := newTask(t, s, board, 0, "C")

	order := func(column int64) []string {
		page, _ := s.ListTasks(ctx, board.ID, model.TaskFilter{State: model.StateActive, ColumnID: column, Limit: 50})
		var titles []string
		for _, task := range page.Items {
			titles = append(titles, task.Title)
		}
		return titles
	}

	// Reorder: C goes above A.
	if _, err := s.MoveTask(ctx, c.ID, todo, &a.ID); err != nil {
		t.Fatal(err)
	}
	if got := order(todo); len(got) != 3 || got[0] != "C" || got[1] != "A" || got[2] != "B" {
		t.Fatalf("after reorder: %v", got)
	}

	// Move: A goes to the bottom of In Progress.
	moved, err := s.MoveTask(ctx, a.ID, doing, nil)
	if err != nil || moved.ColumnID != doing {
		t.Fatalf("move: %+v %v", moved, err)
	}
	if got := order(todo); len(got) != 2 || got[0] != "C" || got[1] != "B" {
		t.Fatalf("todo after move: %v", got)
	}

	// before_task_id must be in the target column and not the task itself.
	var v *ValidationError
	if _, err := s.MoveTask(ctx, b.ID, doing, &c.ID); !errors.As(err, &v) {
		t.Fatalf("before task in other column: got %v", err)
	}
	if _, err := s.MoveTask(ctx, b.ID, todo, &b.ID); !errors.As(err, &v) {
		t.Fatalf("before itself: got %v", err)
	}
}

func TestConcurrentMoves(t *testing.T) {
	s := newTestService(t)
	board := newBoard(t, s)
	var tasks []model.Task
	for i := 0; i < 20; i++ {
		tasks = append(tasks, newTask(t, s, board, 0, "Task"))
	}

	// 20 moves at the same time: none may be lost or duplicated (US-19).
	var wg sync.WaitGroup
	for _, task := range tasks {
		wg.Add(1)
		go func(id int64) {
			defer wg.Done()
			s.MoveTask(ctx, id, board.Columns[1].ID, nil)
		}(task.ID)
	}
	wg.Wait()

	page, _ := s.ListTasks(ctx, board.ID, model.TaskFilter{State: model.StateActive, ColumnID: board.Columns[1].ID, Limit: 50})
	positions := map[int64]bool{}
	for _, task := range page.Items {
		positions[task.Position] = true
	}
	if len(page.Items) != 20 || len(positions) != 20 {
		t.Fatalf("got %d tasks with %d different positions", len(page.Items), len(positions))
	}
}

func TestArchiveAndTrash(t *testing.T) {
	s := newTestService(t)
	board := newBoard(t, s)
	task := newTask(t, s, board, 0, "Task")
	newTask(t, s, board, 0, "Other")

	steps := []struct {
		name   string
		action func(context.Context, int64) (model.Task, error)
		state  string
	}{
		{"archive", s.ArchiveTask, model.StateArchived},
		{"trash archived", s.TrashTask, model.StateTrashed},
		{"restore to archive", s.RestoreTask, model.StateArchived},
		{"unarchive", s.UnarchiveTask, model.StateActive},
		{"trash active", s.TrashTask, model.StateTrashed},
		{"restore to board", s.RestoreTask, model.StateActive},
	}
	for _, step := range steps {
		got, err := step.action(ctx, task.ID)
		if err != nil || got.State != step.state {
			t.Fatalf("%s: state %q, err %v", step.name, got.State, err)
		}
	}

	// Coming back to the board puts the task at the bottom of its column.
	got, _ := s.GetTask(ctx, task.ID)
	if got.Position != 3072 || got.ArchivedAt != nil || got.TrashedAt != nil {
		t.Fatalf("after restore: %+v", got)
	}

	// Actions that don't fit the current state.
	if _, err := s.UnarchiveTask(ctx, task.ID); !errors.Is(err, ErrInvalidStateTransition) {
		t.Fatalf("unarchive active: got %v", err)
	}
	if _, err := s.RestoreTask(ctx, task.ID); !errors.Is(err, ErrInvalidStateTransition) {
		t.Fatalf("restore active: got %v", err)
	}
}

func TestDeleteAndEmptyTrash(t *testing.T) {
	s := newTestService(t)
	board := newBoard(t, s)
	a := newTask(t, s, board, 0, "A")
	b := newTask(t, s, board, 0, "B")
	c := newTask(t, s, board, 0, "C")

	// Only trashed tasks can be deleted for good.
	if err := s.DeleteTask(ctx, a.ID); !errors.Is(err, ErrTaskNotTrashed) {
		t.Fatalf("delete active: got %v", err)
	}
	s.TrashTask(ctx, a.ID)
	if err := s.DeleteTask(ctx, a.ID); err != nil {
		t.Fatal(err)
	}

	// Empty trash removes only the trashed tasks.
	s.TrashTask(ctx, b.ID)
	count, err := s.EmptyTrash(ctx, board.ID)
	if err != nil || count != 1 {
		t.Fatalf("empty trash: %d %v", count, err)
	}
	details, _ := s.GetBoard(ctx, board.ID)
	if details.Counts != (model.TaskCounts{Active: 1}) {
		t.Fatalf("counts: %+v", details.Counts)
	}
	if _, err := s.GetTask(ctx, c.ID); err != nil {
		t.Fatalf("active task should stay: %v", err)
	}
}

func TestListFiltersAndPaging(t *testing.T) {
	s := newTestService(t)
	board := newBoard(t, s)
	col := board.Columns[0].ID
	s.CreateTask(ctx, model.Task{BoardID: board.ID, ColumnID: col, Title: "Fix login bug", Priority: ptr("high"), DueDate: date("2026-06-01")})
	s.CreateTask(ctx, model.Task{BoardID: board.ID, ColumnID: col, Title: "Write docs", Description: ptr("About the LOGIN page"), Priority: ptr("low")})
	s.CreateTask(ctx, model.Task{BoardID: board.ID, ColumnID: col, Title: "Release", DueDate: date("2026-07-01")})

	tests := []struct {
		name   string
		filter model.TaskFilter
		want   int
	}{
		{"all", model.TaskFilter{}, 3},
		{"search title and description", model.TaskFilter{Query: "login"}, 2},
		{"priority", model.TaskFilter{Priorities: []string{"high", "low"}}, 2},
		{"due range", model.TaskFilter{DueFrom: date("2026-06-10"), DueTo: date("2026-07-31")}, 1},
		{"overdue", model.TaskFilter{Overdue: true}, 1},
		{"archived", model.TaskFilter{State: model.StateArchived}, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.filter.State == "" {
				tc.filter.State = model.StateActive
			}
			tc.filter.Limit = 50
			page, err := s.ListTasks(ctx, board.ID, tc.filter)
			if err != nil || len(page.Items) != tc.want {
				t.Fatalf("got %d items, err %v", len(page.Items), err)
			}
		})
	}

	// Two pages of two and one.
	first, _ := s.ListTasks(ctx, board.ID, model.TaskFilter{State: model.StateActive, Limit: 2})
	if len(first.Items) != 2 || first.NextCursor == nil {
		t.Fatalf("first page: %+v", first)
	}
	second, _ := s.ListTasks(ctx, board.ID, model.TaskFilter{State: model.StateActive, Limit: 2, Cursor: *first.NextCursor})
	if len(second.Items) != 1 || second.NextCursor != nil || second.Items[0].Title != "Release" {
		t.Fatalf("second page: %+v", second)
	}

	// Bad filter values are all reported.
	_, err := s.ListTasks(ctx, board.ID, model.TaskFilter{State: "deleted", Limit: 0, DueFrom: date("2026-02-01"), DueTo: date("2026-01-01")})
	var v *ValidationError
	if !errors.As(err, &v) || len(v.Fields) != 3 {
		t.Fatalf("want 3 field errors, got %v", err)
	}
}
