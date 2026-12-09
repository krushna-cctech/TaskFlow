package service

import (
	"context"
	"errors"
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

func newBoard(t *testing.T, s *service) model.Board {
	t.Helper()
	board, err := s.CreateBoard(ctx, "Website")
	if err != nil {
		t.Fatal(err)
	}
	return board
}

func newTask(t *testing.T, s *service, board model.Board, title string) model.Task {
	t.Helper()
	task, err := s.CreateTask(ctx, model.Task{BoardID: board.ID, Title: title})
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

	// The name is trimmed.
	board, err := s.CreateBoard(ctx, "  Website  ")
	if err != nil || board.Name != "Website" {
		t.Fatalf("create: %+v %v", board, err)
	}

	// Blank and too long names are rejected.
	for _, name := range []string{"   ", string(make([]rune, 101))} {
		var v *ValidationError
		if _, err := s.CreateBoard(ctx, name); !errors.As(err, &v) {
			t.Fatalf("name %q: want validation error, got %v", name, err)
		}
	}

	// Rename keeps the same rules.
	renamed, err := s.RenameBoard(ctx, board.ID, "Site")
	if err != nil || renamed.Name != "Site" {
		t.Fatalf("rename: %+v %v", renamed, err)
	}

	// Delete removes the board and its tasks.
	task := newTask(t, s, board, "Task")
	if err := s.DeleteBoard(ctx, board.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetBoard(ctx, board.ID); !errors.Is(err, repository.ErrBoardNotFound) {
		t.Fatalf("board should be gone, got %v", err)
	}
	if _, err := s.GetTask(ctx, task.ID); !errors.Is(err, repository.ErrTaskNotFound) {
		t.Fatalf("task should be gone, got %v", err)
	}
}

func TestCreateTask(t *testing.T) {
	s := newTestService(t)
	board := newBoard(t, s)

	// Without a status a task starts in todo.
	task := newTask(t, s, board, "  Write docs  ")
	if task.Title != "Write docs" || task.Status != model.StatusTodo || task.State != model.StateActive || task.Version != 1 {
		t.Fatalf("got %+v", task)
	}

	// All invalid fields are reported together.
	_, err := s.CreateTask(ctx, model.Task{BoardID: board.ID, Title: " ", Status: "blocked", Priority: ptr("urgent")})
	var v *ValidationError
	if !errors.As(err, &v) || len(v.Fields) != 3 {
		t.Fatalf("want 3 field errors, got %v", err)
	}

	// Unknown board.
	if _, err := s.CreateTask(ctx, model.Task{BoardID: 99, Title: "x"}); !errors.Is(err, repository.ErrBoardNotFound) {
		t.Fatalf("unknown board: got %v", err)
	}
}

func TestUpdateTask(t *testing.T) {
	s := newTestService(t)
	board := newBoard(t, s)
	task, _ := s.CreateTask(ctx, model.Task{BoardID: board.ID, Title: "Old", Priority: ptr("high")})

	// Change the title and status and clear the priority.
	updated, err := s.UpdateTask(ctx, task.ID, model.TaskUpdate{Version: 1, Title: ptr("New"), Status: ptr(model.StatusInProgress), PrioritySet: true})
	if err != nil || updated.Title != "New" || updated.Status != model.StatusInProgress || updated.Priority != nil || updated.Version != 2 {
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

func TestArchiveAndTrash(t *testing.T) {
	s := newTestService(t)
	board := newBoard(t, s)
	task := newTask(t, s, board, "Task")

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

	got, _ := s.GetTask(ctx, task.ID)
	if got.ArchivedAt != nil || got.TrashedAt != nil || got.Version != 7 {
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
	a := newTask(t, s, board, "A")
	b := newTask(t, s, board, "B")
	c := newTask(t, s, board, "C")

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
	if _, err := s.GetTask(ctx, c.ID); err != nil {
		t.Fatalf("active task should stay: %v", err)
	}
}

func TestListFiltersAndPaging(t *testing.T) {
	s := newTestService(t)
	board := newBoard(t, s)
	s.CreateTask(ctx, model.Task{BoardID: board.ID, Title: "Release", Status: model.StatusDone, DueDate: date("2026-07-01")})
	s.CreateTask(ctx, model.Task{BoardID: board.ID, Title: "Fix login bug", Priority: ptr("high"), DueDate: date("2026-06-01")})
	s.CreateTask(ctx, model.Task{BoardID: board.ID, Title: "Write docs", Status: model.StatusInProgress, Description: ptr("About the LOGIN page"), Priority: ptr("low")})

	tests := []struct {
		name   string
		filter model.TaskFilter
		want   int
	}{
		{"all", model.TaskFilter{}, 3},
		{"status", model.TaskFilter{Status: model.StatusDone}, 1},
		{"search title and description", model.TaskFilter{Query: "login"}, 2},
		{"priority", model.TaskFilter{Priorities: []string{"high", "low"}}, 2},
		{"due range", model.TaskFilter{DueFrom: date("2026-06-10"), DueTo: date("2026-07-31")}, 1},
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

	// The board view goes todo, in progress, done.
	all, _ := s.ListTasks(ctx, board.ID, model.TaskFilter{State: model.StateActive, Limit: 50})
	if all.Items[0].Title != "Fix login bug" || all.Items[1].Title != "Write docs" || all.Items[2].Title != "Release" {
		t.Fatalf("wrong order: %v, %v, %v", all.Items[0].Title, all.Items[1].Title, all.Items[2].Title)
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
	_, err := s.ListTasks(ctx, board.ID, model.TaskFilter{State: "deleted", Status: "blocked", Limit: 0})
	var v *ValidationError
	if !errors.As(err, &v) || len(v.Fields) != 3 {
		t.Fatalf("want 3 field errors, got %v", err)
	}
}
