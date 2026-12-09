package service

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/krushna-cctech/TaskFlow/model"
)

// ListTasks returns one page of a board's tasks, filtered and sorted for
// the board view, the archive view or the trash view (US-11, US-13, US-15).
func (s *service) ListTasks(_ context.Context, boardID int64, f model.TaskFilter) (model.TaskPage, error) {
	s.mtx.RLock()
	defer s.mtx.RUnlock()

	if _, err := s.boards.GetOne(boardID); err != nil {
		return model.TaskPage{}, err
	}
	offset, err := checkFilter(f)
	if err != nil {
		return model.TaskPage{}, err
	}
	all, err := s.tasks.GetMany(boardID)
	if err != nil {
		return model.TaskPage{}, err
	}

	// Keep only the tasks that match every filter.
	query := strings.ToLower(strings.TrimSpace(f.Query))
	matched := []model.Task{}
	for _, t := range all {
		if matches(t, f, query) {
			matched = append(matched, t)
		}
	}
	sortTasks(matched, f.State)

	// Cut out the requested page. The next cursor is where the next page starts.
	page := model.TaskPage{Items: []model.Task{}}
	if offset < len(matched) {
		end := offset + f.Limit
		if end < len(matched) {
			next := strconv.Itoa(end)
			page.NextCursor = &next
		} else {
			end = len(matched)
		}
		page.Items = matched[offset:end]
	}
	return page, nil
}

// CreateTask adds a task to a board. The status is "todo" unless one is
// given (US-04).
func (s *service) CreateTask(_ context.Context, task model.Task) (model.Task, error) {
	s.mtx.Lock()
	defer s.mtx.Unlock()

	if _, err := s.boards.GetOne(task.BoardID); err != nil {
		return model.Task{}, err
	}
	if task.Status == "" {
		task.Status = model.StatusTodo
	}

	// Check every field first, so the client sees all problems at once.
	var v ValidationError
	task.Title = checkTitle(&v, task.Title)
	checkDescription(&v, task.Description)
	checkPriority(&v, task.Priority)
	checkStatus(&v, task.Status)
	if err := v.Err(); err != nil {
		return model.Task{}, err
	}

	now := s.timestamp()
	task.State = model.StateActive
	task.Version = 1
	task.CreatedAt = now
	task.UpdatedAt = now
	return s.tasks.Create(task)
}

// GetTask returns one task with all its details (US-05).
func (s *service) GetTask(_ context.Context, id int64) (model.Task, error) {
	s.mtx.RLock()
	defer s.mtx.RUnlock()

	return s.tasks.GetOne(id)
}

// UpdateTask edits an active task, including its status. The request must
// carry the version it was based on; if someone saved in between, nothing is
// changed and the latest task is returned in a ConflictError (US-06, US-07,
// US-09, US-10, US-19).
func (s *service) UpdateTask(_ context.Context, id int64, u model.TaskUpdate) (model.Task, error) {
	s.mtx.Lock()
	defer s.mtx.Unlock()

	task, err := s.tasks.GetOne(id)
	if err != nil {
		return model.Task{}, err
	}
	if task.State != model.StateActive {
		return model.Task{}, ErrTaskNotActive
	}

	var v ValidationError
	if u.Version < 1 {
		v.Add("version", "Version must be a positive integer.")
	}
	if u.Title != nil {
		title := checkTitle(&v, *u.Title)
		u.Title = &title
	}
	if u.Status != nil {
		checkStatus(&v, *u.Status)
	}
	checkDescription(&v, u.Description)
	checkPriority(&v, u.Priority)
	if err := v.Err(); err != nil {
		return model.Task{}, err
	}

	if u.Version != task.Version {
		return model.Task{}, &ConflictError{Current: task}
	}

	// Apply only what was sent. A *Set field sent as null clears the value.
	if u.Title != nil {
		task.Title = *u.Title
	}
	if u.Status != nil {
		task.Status = *u.Status
	}
	if u.DescriptionSet {
		task.Description = u.Description
	}
	if u.DueDateSet {
		task.DueDate = u.DueDate
	}
	if u.PrioritySet {
		task.Priority = u.Priority
	}
	return s.save(task)
}

// ArchiveTask takes an active task off the board but keeps it (US-12).
func (s *service) ArchiveTask(_ context.Context, id int64) (model.Task, error) {
	return s.changeState(id, func(t *model.Task, now time.Time) error {
		if t.State != model.StateActive {
			return ErrInvalidStateTransition
		}
		t.State = model.StateArchived
		t.ArchivedAt = &now
		return nil
	})
}

// UnarchiveTask puts an archived task back on the board (US-13).
func (s *service) UnarchiveTask(_ context.Context, id int64) (model.Task, error) {
	return s.changeState(id, func(t *model.Task, _ time.Time) error {
		if t.State != model.StateArchived {
			return ErrInvalidStateTransition
		}
		t.State = model.StateActive
		t.ArchivedAt = nil
		return nil
	})
}

// TrashTask moves an active or archived task to the trash. It is not a
// permanent delete (US-14).
func (s *service) TrashTask(_ context.Context, id int64) (model.Task, error) {
	return s.changeState(id, func(t *model.Task, now time.Time) error {
		if t.State != model.StateActive && t.State != model.StateArchived {
			return ErrInvalidStateTransition
		}
		t.StateBeforeTrash = t.State // remember where restore sends it back
		t.State = model.StateTrashed
		t.TrashedAt = &now
		return nil
	})
}

// RestoreTask takes a task out of the trash and sends it back to where it
// was: the board or the archive (US-15).
func (s *service) RestoreTask(_ context.Context, id int64) (model.Task, error) {
	return s.changeState(id, func(t *model.Task, _ time.Time) error {
		if t.State != model.StateTrashed {
			return ErrInvalidStateTransition
		}
		t.State = t.StateBeforeTrash
		t.StateBeforeTrash = ""
		t.TrashedAt = nil
		return nil
	})
}

// DeleteTask removes a task for good. Only trashed tasks can be deleted (US-16).
func (s *service) DeleteTask(_ context.Context, id int64) error {
	s.mtx.Lock()
	defer s.mtx.Unlock()

	task, err := s.tasks.GetOne(id)
	if err != nil {
		return err
	}
	if task.State != model.StateTrashed {
		return ErrTaskNotTrashed
	}
	return s.tasks.Delete(id)
}

// changeState is shared by archive, unarchive, trash and restore: load the
// task, let change() check and update the state, then save it.
func (s *service) changeState(id int64, change func(t *model.Task, now time.Time) error) (model.Task, error) {
	s.mtx.Lock()
	defer s.mtx.Unlock()

	task, err := s.tasks.GetOne(id)
	if err != nil {
		return model.Task{}, err
	}
	if err := change(&task, s.timestamp()); err != nil {
		return model.Task{}, err
	}
	return s.save(task)
}

// save stores a changed task with version + 1 and a new updated_at.
func (s *service) save(task model.Task) (model.Task, error) {
	task.Version++
	task.UpdatedAt = s.timestamp()
	return s.tasks.Update(task)
}

// matches says whether a task passes every filter of the list request.
func matches(t model.Task, f model.TaskFilter, query string) bool {
	if t.State != f.State {
		return false
	}
	if f.Status != "" && t.Status != f.Status {
		return false
	}
	if len(f.Priorities) > 0 && (t.Priority == nil || !contains(f.Priorities, *t.Priority)) {
		return false
	}
	if query != "" {
		inTitle := strings.Contains(strings.ToLower(t.Title), query)
		inDescription := t.Description != nil && strings.Contains(strings.ToLower(*t.Description), query)
		if !inTitle && !inDescription {
			return false
		}
	}
	// A due date filter only keeps tasks that have a due date in the range.
	if f.DueFrom != nil && (t.DueDate == nil || t.DueDate.Before(*f.DueFrom)) {
		return false
	}
	if f.DueTo != nil && (t.DueDate == nil || t.DueDate.After(*f.DueTo)) {
		return false
	}
	return true
}

// sortTasks orders the list for each view: the board goes by status (todo,
// in progress, done) and then oldest first, the archive and trash show the
// newest first.
func sortTasks(tasks []model.Task, state string) {
	sort.Slice(tasks, func(i, j int) bool {
		a, b := tasks[i], tasks[j]
		switch state {
		case model.StateArchived:
			if !a.ArchivedAt.Equal(*b.ArchivedAt) {
				return a.ArchivedAt.After(*b.ArchivedAt)
			}
			return a.ID > b.ID
		case model.StateTrashed:
			if !a.TrashedAt.Equal(*b.TrashedAt) {
				return a.TrashedAt.After(*b.TrashedAt)
			}
			return a.ID > b.ID
		default:
			if a.Status != b.Status {
				return statusOrder(a.Status) < statusOrder(b.Status)
			}
			return a.ID < b.ID
		}
	})
}

// statusOrder is the left-to-right order of the statuses on a board.
func statusOrder(status string) int {
	switch status {
	case model.StatusTodo:
		return 0
	case model.StatusInProgress:
		return 1
	default:
		return 2
	}
}

func contains(list []string, value string) bool {
	for _, v := range list {
		if v == value {
			return true
		}
	}
	return false
}
